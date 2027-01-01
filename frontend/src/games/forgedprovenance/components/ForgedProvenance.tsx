import type { TFunction } from 'i18next'
import { type CSSProperties, useEffect, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useReducedMotionPreference } from '@/hooks/useMotionPreference'
import type { SimultaneousPhase } from '@/lib/schema-generated.zod'
import { useGameSounds } from '@/lib/sfx'
import { type Announcement, SeatAnnouncement, SeatAnnouncements } from '@/ui/announcements'
import { Avatar, avatarFromList } from '@/ui/avatar'
import { HintMarker, hintTargetClass, useHintsEnabled } from '@/ui/hints'
import { GameTable, TableNotes, useFloatingHeight } from '@/ui/layout'
import { SeatReaction } from '@/ui/reactions'
import { RevealDialog, useRevealQueue } from '@/ui/reveal'
import { SeatTarget, SeatTargetingProvider } from '@/ui/seats'
import { useGameHotkeys } from '@/ui/shortcuts'
import { BoardStage } from '@/ui/stage'
import { testId } from '@/utils/testId'
import { FORGED_PROVENANCE_HOTKEYS } from '../shortcuts'
import { Crate } from './Crate'
import { CrateStack } from './CrateStack'
import { Emblem } from './Emblem'
import { endLine } from './endLine'
import styles from './ForgedProvenance.module.css'
import { asIdentity, IDENTITY_ART } from './identityData'
import { LostCrateDialog } from './LostCrateDialog'
import {
  addPayload,
  bidOf,
  bidPayload,
  chooseStarterPayload,
  clampBid,
  committedTile,
  countTiles,
  discardPayload,
  livePlayers,
  minBid,
  othersOf,
  PASS_PAYLOAD,
  placePayload,
  revealedOf,
  revealPayload,
  revealsLeft,
  revealTargets,
  tableTotal,
} from './logic'
import { SealTrack } from './SealToken'
import { forgedProvenanceSoundEvents, forgedProvenanceSounds } from './sounds'
import { TileTrack } from './TileTrack'
import { type ForgedProvenanceState, type PlayerInfo, TILES, type Tile } from './types'

interface Props {
  state: ForgedProvenanceState
  currentPlayerId: string
  localPlayerId: string
  /** May return a promise of whether the server accepted the move. */
  onMove: (payload: Record<string, unknown>) => Promise<boolean> | undefined
  disabled: boolean
  isOver: boolean
  players?: PlayerInfo[]
  /** The opening's simultaneous phase: who still owes a crate, the own one. */
  phase?: SimultaneousPhase | null
}

type Name = (id: string) => string

/** Forged Provenance renderer. @package */
export function ForgedProvenance({
  state,
  currentPlayerId,
  localPlayerId,
  onMove,
  disabled,
  isOver,
  players = [],
  phase = null,
}: Props) {
  const { t } = useTranslation()
  useGameSounds(forgedProvenanceSounds, state, forgedProvenanceSoundEvents)
  const reduced = useReducedMotionPreference()
  const me = localPlayerId
  const isSpectator = !state.players.includes(me)
  const gameOver = isOver || state.phase === 'over'
  const live = livePlayers(state)
  const meLive = !isSpectator && live.includes(me)
  const opening = state.phase === 'opening'

  // In the opening every dealer acts at once: the session's phase says who
  // still owes a crate (without it, a live dealer is taken to owe one).
  const placedTile = opening ? committedTile(phase?.own_move) : null
  const owesOpening =
    opening && meLive && placedTile === null && (phase ? phase.pending.includes(me) : true)
  const isOwnTurn = !gameOver && !isSpectator && (opening ? owesOpening : currentPlayerId === me)
  const canAct = isOwnTurn && !disabled
  const hints = useHintsEnabled() && !isSpectator && !gameOver

  const hand = state.hands[me] ?? []
  const held = countTiles(hand)
  const total = tableTotal(state)

  const [pick, setPick] = useState<Tile | null>(null)
  // The typed bid, kept as text so it can be edited freely; the bid sent is
  // it clamped into the legal range.
  const [amount, setAmount] = useState(() => String(minBid(state)))
  const [pending, setPending] = useState(false)
  const [dialogHidden, setDialogHidden] = useState(false)
  const [statusRef, statusHeight] = useFloatingHeight<HTMLDivElement>()

  // Every server step invalidates what the player was composing.
  // biome-ignore lint/correctness/useExhaustiveDependencies: reset on every server step
  useEffect(() => {
    setPick(null)
    setAmount(String(minBid(state)))
    setPending(false)
    setDialogHidden(false)
  }, [state.phase, state.round, state.bids.length, state.reveals.length, currentPlayerId])

  // A commit the server held (phase.own_move) is final: stop waiting on it.
  useEffect(() => {
    if (placedTile) setPending(false)
  }, [placedTile])

  // A crate lost at random (a rival's Cursed Forgery stopped the appraisal)
  // is news only to its loser: it is kept until they close it.
  const reveals = useRevealQueue(isSpectator ? null : lostCrateRevealOf(state, me))
  const shownReveal = reveals.current

  const name: Name = id =>
    id === me
      ? t('forgedprovenance.you')
      : (players.find(p => p.id === id)?.username ?? id.slice(0, 8))

  const placing = canAct && (opening || state.phase === 'placement')
  const bidding = canAct && (state.phase === 'placement' || state.phase === 'bidding')
  const appraising = canAct && state.phase === 'appraisal'
  const discarding = canAct && state.phase === 'discard'
  const choosing = canAct && state.phase === 'choose_starter'
  const targets = appraising ? revealTargets(state) : []
  const legalPick = (tile: Tile) => placing && held[tile] > 0
  const chosen = pick !== null && legalPick(pick) ? pick : null
  const bidAmount = clampBid(state, Number(amount))
  const canBid = bidding && !pending && total >= minBid(state)

  async function send(payload: Record<string, unknown>) {
    if (!canAct || pending) return
    setPending(true)
    const ok = await onMove(payload)
    if (ok === false) setPending(false)
  }
  function placePicked() {
    if (!chosen || pending) return
    send(opening ? placePayload(chosen) : addPayload(chosen))
  }

  useGameHotkeys('forgedprovenance', [
    {
      hotkey: FORGED_PROVENANCE_HOTKEYS['forgedprovenance.pickRelic'],
      run: () => setPick('relic'),
      enabled: legalPick('relic') && !pending,
    },
    {
      hotkey: FORGED_PROVENANCE_HOTKEYS['forgedprovenance.pickForgery'],
      run: () => setPick('forgery'),
      enabled: legalPick('forgery') && !pending,
    },
    {
      hotkey: FORGED_PROVENANCE_HOTKEYS['forgedprovenance.place'],
      run: placePicked,
      enabled: chosen !== null && !pending,
    },
    {
      hotkey: FORGED_PROVENANCE_HOTKEYS['forgedprovenance.bid'],
      run: () => send(bidPayload(bidAmount)),
      enabled: canBid,
    },
    {
      hotkey: FORGED_PROVENANCE_HOTKEYS['forgedprovenance.pass'],
      run: () => send({ ...PASS_PAYLOAD }),
      enabled: bidding && state.phase === 'bidding' && !pending,
    },
  ])

  const notes = (
    <TableNotes label={t('forgedprovenance.notes')} tid='fp-notes'>
      <p className={styles.note}>{t('forgedprovenance.noteGoal')}</p>
      <p className={styles.note}>{t('forgedprovenance.noteAppraise')}</p>
      <p className={styles.note}>{t('forgedprovenance.noteLoss')}</p>
    </TableNotes>
  )

  const controls = (
    <Controls
      t={t}
      state={state}
      me={me}
      name={name}
      pending={pending}
      placing={placing}
      chosen={chosen}
      opening={opening}
      onPlace={placePicked}
      bidding={bidding}
      canBid={canBid}
      bidAmount={bidAmount}
      amountText={amount}
      onAmount={setAmount}
      onBid={() => send(bidPayload(bidAmount))}
      onPass={() => send({ ...PASS_PAYLOAD })}
      appraising={appraising}
      discarding={discarding && dialogHidden}
      onReopen={() => setDialogHidden(false)}
      choosing={choosing}
      handEmpty={hand.length === 0}
    />
  )

  const statusBar = (
    <div
      ref={statusRef}
      className={styles.statusBar}
      data-turn={isOwnTurn || undefined}
      data-over={gameOver || undefined}
    >
      {notes}
      <div className={styles.statusText}>
        <StatusLine
          t={t}
          state={state}
          me={me}
          currentPlayerId={currentPlayerId}
          isOwnTurn={isOwnTurn}
          gameOver={gameOver}
          placedTile={placedTile}
          phase={phase}
          spectator={isSpectator}
          name={name}
        />
        {controls}
      </div>
    </div>
  )

  const seats = isSpectator ? state.players : othersOf(state.players, me)

  // The eliminated appraiser picks the next starter at the table.
  const targeting = choosing
    ? {
        seats: Object.fromEntries(
          live.map(q => [
            q,
            {
              available: true as const,
              label: t('forgedprovenance.targetStarter', { name: name(q) }),
            },
          ]),
        ),
        selected: null,
        onPick: (q: string) => send(chooseStarterPayload(q)),
      }
    : null

  return (
    <SeatTargetingProvider value={targeting}>
      <SeatAnnouncements items={calls(state, t, name)}>
        <GameTable
          tid='fp-board'
          top={
            <section
              className={styles.seats}
              data-count={seats.length}
              aria-label={t('forgedprovenance.rivals')}
            >
              {seats.map(p => (
                <SeatTarget key={p} playerId={p}>
                  <Seat
                    t={t}
                    state={state}
                    playerId={p}
                    info={players.find(i => i.id === p)}
                    current={!gameOver && !opening && p === currentPlayerId}
                    committed={opening && (phase?.committed.includes(p) ?? false)}
                    name={name}
                  />
                </SeatTarget>
              ))}
            </section>
          }
          board={
            <BoardStage
              label={t('forgedprovenance.floor')}
              maxFitScale={1.6}
              maxZoom={3}
              insets={{ bottom: statusHeight }}
              tid='fp-stage'
            >
              <Floor
                t={t}
                state={state}
                me={me}
                name={name}
                targets={targets}
                hints={hints}
                pending={pending}
                reduced={reduced}
                onReveal={owner => send(revealPayload(owner))}
              />
            </BoardStage>
          }
          bottom={
            isSpectator ? (
              <section className={styles.seat} data-spectator='' aria-label={t('game.spectating')}>
                <div className={styles.seatInfo}>{statusBar}</div>
              </section>
            ) : (
              <section
                className={styles.seat}
                data-current={isOwnTurn || undefined}
                aria-label={t('forgedprovenance.yourSeat')}
                {...testId('fp-own-seat')}
              >
                <div className={styles.seatInfo}>
                  {statusBar}
                  <div className={styles.plate}>
                    <SeatAnnouncement playerId={me} standalone={true} />
                    <span className={styles.playerName}>
                      {isOwnTurn && (
                        <span className={styles.turnMarker} aria-hidden='true'>
                          ▶
                        </span>
                      )}
                      <IdentityBadge t={t} identity={state.identities[me]} />
                    </span>
                    <span className={styles.plateRow}>
                      <TileTrack
                        owned={state.tile_counts[me] ?? 0}
                        label={t('forgedprovenance.tilesOwned', {
                          count: state.tile_counts[me] ?? 0,
                        })}
                      />
                      <SealTrack
                        count={state.seals[me] ?? 0}
                        label={t('forgedprovenance.sealsOf', { count: state.seals[me] ?? 0 })}
                      />
                    </span>
                  </div>
                </div>
                <div className={styles.handArea}>
                  <Hand
                    t={t}
                    held={held}
                    placing={placing}
                    pending={pending}
                    chosen={chosen}
                    hints={hints}
                    eliminated={state.eliminated.includes(me)}
                    onPick={tile => setPick(chosen === tile ? null : tile)}
                  />
                </div>
              </section>
            )
          }
        />
        {discarding && !dialogHidden && (
          <LostCrateDialog
            held={held}
            pending={pending}
            onLose={tile => send(discardPayload(tile))}
            onClose={() => setDialogHidden(true)}
          />
        )}
        {shownReveal && (
          <RevealDialog
            title={t('forgedprovenance.lostReveal.title', { name: name(shownReveal.forgeryOwner) })}
            art={<Crate state={shownReveal.tile} />}
            caption={t(`forgedprovenance.youLost.${shownReveal.tile}`)}
            waiting={reveals.waiting}
            onClose={reveals.dismiss}
          />
        )}
      </SeatAnnouncements>
    </SeatTargetingProvider>
  )
}

/**
 * Every bid and pass of this round's auction, said out loud at the table.
 * @package
 */
export function calls(state: ForgedProvenanceState, t: TFunction, name: Name): Announcement[] {
  return state.bids.map((call, i) => ({
    key: `${state.round}:${i}`,
    playerId: call.player,
    name: name(call.player),
    text:
      call.amount > 0
        ? t('forgedprovenance.announce.bid', { n: call.amount })
        : t('forgedprovenance.announce.pass'),
  }))
}

// ---------------------------------------------------------------------------
// Seats
// ---------------------------------------------------------------------------

function IdentityBadge({ t, identity }: { t: TFunction; identity: string | undefined }) {
  const id = asIdentity(identity)
  const art = IDENTITY_ART[id]
  return (
    <span className={styles.identity} style={{ '--fp-ink': art.ink } as CSSProperties}>
      <span className={styles.emblem}>
        <Emblem glyph={art.emblem} />
      </span>
      {t(`forgedprovenance.identities.${id}`)}
    </span>
  )
}

function Seat({
  t,
  state,
  playerId,
  info,
  current,
  committed,
  name,
}: {
  t: TFunction
  state: ForgedProvenanceState
  playerId: string
  info?: PlayerInfo
  current: boolean
  committed: boolean
  name: Name
}) {
  const out = state.eliminated.includes(playerId)
  const passed = state.passed.includes(playerId)
  const bid = bidOf(state, playerId)
  const owned = state.tile_counts[playerId] ?? 0
  const seals = state.seals[playerId] ?? 0
  return (
    <section
      className={styles.rival}
      data-current={current || undefined}
      data-out={out || undefined}
      aria-label={t('forgedprovenance.seatOf', { name: name(playerId) })}
      {...testId(`fp-seat-${playerId}`)}
    >
      <header className={styles.rivalHeader}>
        <SeatReaction playerId={playerId}>
          <Avatar playerId={playerId} spec={avatarFromList(info)} size='xs' />
        </SeatReaction>
        <span className={styles.playerName}>
          {current && (
            <span className={styles.turnMarker} aria-hidden='true'>
              ▶
            </span>
          )}
          {name(playerId)}
          {info?.is_bot && <span className={styles.badge}>{t('room.bot')}</span>}
        </span>
      </header>
      <IdentityBadge t={t} identity={state.identities[playerId]} />
      <div className={styles.rivalBody}>
        <TileTrack owned={owned} label={t('forgedprovenance.tilesOwned', { count: owned })} />
        <SealTrack count={seals} label={t('forgedprovenance.sealsOf', { count: seals })} />
      </div>
      <div className={styles.roles}>
        {out && <span className={styles.role}>{t('forgedprovenance.out')}</span>}
        {committed && <span className={styles.role}>{t('forgedprovenance.placed')}</span>}
        {state.starter === playerId && !out && state.phase !== 'over' && (
          <span className={styles.role}>{t('forgedprovenance.starts')}</span>
        )}
        {state.appraiser === playerId && state.phase === 'appraisal' && (
          <span className={styles.role}>{t('forgedprovenance.appraiser')}</span>
        )}
        {state.phase === 'bidding' && bid > 0 && !passed && (
          <span className={styles.role}>{t('forgedprovenance.bidBadge', { count: bid })}</span>
        )}
        {state.phase === 'bidding' && passed && (
          <span className={styles.role}>{t('forgedprovenance.passedBadge')}</span>
        )}
      </div>
    </section>
  )
}

// ---------------------------------------------------------------------------
// The auction floor (on the BoardStage): every dealer's stack
// ---------------------------------------------------------------------------

function Floor({
  t,
  state,
  me,
  name,
  targets,
  hints,
  pending,
  reduced,
  onReveal,
}: {
  t: TFunction
  state: ForgedProvenanceState
  me: string
  name: Name
  targets: string[]
  hints: boolean
  pending: boolean
  reduced: boolean
  onReveal: (owner: string) => void
}) {
  const [lastCount, setLastCount] = useState(state.reveals.length)
  const fresh = reduced ? 0 : Math.max(0, state.reveals.length - lastCount)
  useEffect(() => {
    const id = window.setTimeout(() => setLastCount(state.reveals.length), 600)
    return () => window.clearTimeout(id)
  }, [state.reveals.length])
  const lastOwner = state.reveals[state.reveals.length - 1]?.owner
  return (
    <div className={styles.floor} data-count={state.players.length} {...testId('fp-floor')}>
      {state.players.map(p => {
        const count = state.stack_counts[p] ?? 0
        const revealed = revealedOf(state, p)
        const isTarget = targets.includes(p)
        const label = stackLabel(t, state, p, name)
        const lot = (
          <>
            <span className={styles.lotName}>{name(p)}</span>
            <CrateStack
              count={count}
              own={p === me ? (state.stacks[me] as Tile[]) : undefined}
              revealed={revealed}
              fresh={p === lastOwner ? fresh : 0}
            />
          </>
        )
        if (isTarget) {
          return (
            <span key={p} className={hints ? `${styles.hinted} ${hintTargetClass}` : styles.hinted}>
              <button
                type='button'
                className={styles.lot}
                data-target=''
                aria-label={t('forgedprovenance.revealFrom', { name: name(p), count })}
                disabled={pending}
                onClick={() => onReveal(p)}
                {...testId(`fp-reveal-${p}`)}
              >
                {lot}
              </button>
              {hints && <HintMarker kind='legal' />}
            </span>
          )
        }
        return (
          <section
            key={p}
            className={styles.lot}
            data-out={state.eliminated.includes(p) || undefined}
            aria-label={label}
            {...testId(`fp-stack-${p}`)}
          >
            {lot}
          </section>
        )
      })}
    </div>
  )
}

/** One stack in words: face-down count and what was revealed. */
function stackLabel(t: TFunction, state: ForgedProvenanceState, p: string, name: Name): string {
  const revealed = revealedOf(state, p)
  const parts = [
    t('forgedprovenance.stackOf', { name: name(p), count: state.stack_counts[p] ?? 0 }),
  ]
  // The owner's own face-down crates, which only the owner's view carries.
  const own = state.stacks[p] ?? []
  if (own.length > 0) {
    parts.push(
      t('forgedprovenance.ownStack', {
        list: own.map(tile => t(`forgedprovenance.tiles.${tile}`)).join(', '),
      }),
    )
  }
  if (revealed.length > 0) {
    parts.push(
      t('forgedprovenance.revealedList', {
        list: revealed.map(tile => t(`forgedprovenance.tiles.${tile}`)).join(', '),
      }),
    )
  }
  if (state.eliminated.includes(p)) parts.push(t('forgedprovenance.out'))
  return parts.join('. ')
}

// ---------------------------------------------------------------------------
// The own hand: one button per crate kind held
// ---------------------------------------------------------------------------

function Hand({
  t,
  held,
  placing,
  pending,
  chosen,
  hints,
  eliminated,
  onPick,
}: {
  t: TFunction
  held: Record<Tile, number>
  placing: boolean
  pending: boolean
  chosen: Tile | null
  hints: boolean
  eliminated: boolean
  onPick: (tile: Tile) => void
}) {
  const kinds = TILES.filter(tile => held[tile] > 0)
  if (eliminated || kinds.length === 0) {
    return (
      <p className={styles.handEmpty} {...testId('fp-hand-empty')}>
        {t(eliminated ? 'forgedprovenance.youAreOut' : 'forgedprovenance.handEmpty')}
      </p>
    )
  }
  return (
    <fieldset className={styles.hand} aria-label={t('forgedprovenance.yourHand')}>
      {kinds.map(tile => {
        const hinted = hints && placing
        const label = t(`forgedprovenance.handTile.${tile}`, { count: held[tile] })
        return (
          <span
            key={tile}
            className={hinted ? `${styles.hinted} ${hintTargetClass}` : styles.hinted}
          >
            <button
              type='button'
              className={styles.handTile}
              aria-pressed={chosen === tile}
              aria-label={hinted ? `${label}. ${t('forgedprovenance.hints.legal')}` : label}
              disabled={!placing || pending}
              onClick={() => onPick(tile)}
              {...testId(`fp-hand-${tile}`)}
            >
              <Crate state={tile} />
              <span className={styles.handCount} aria-hidden='true'>
                ×{held[tile]}
              </span>
            </button>
            {hinted && <HintMarker kind='legal' />}
          </span>
        )
      })}
    </fieldset>
  )
}

// ---------------------------------------------------------------------------
// Controls in the status bar
// ---------------------------------------------------------------------------

function Controls(p: {
  t: TFunction
  state: ForgedProvenanceState
  me: string
  name: Name
  pending: boolean
  placing: boolean
  chosen: Tile | null
  opening: boolean
  onPlace: () => void
  bidding: boolean
  canBid: boolean
  bidAmount: number
  amountText: string
  onAmount: (text: string) => void
  onBid: () => void
  onPass: () => void
  appraising: boolean
  discarding: boolean
  onReopen: () => void
  choosing: boolean
  handEmpty: boolean
}) {
  const { t, state } = p
  const amountId = useId()
  if (p.choosing) {
    // The seats are the choice (SeatTarget); this only says so.
    return (
      <p className={styles.actions} {...testId('fp-pick-starter')}>
        {t('forgedprovenance.pickStarter')}
      </p>
    )
  }
  if (p.discarding) {
    return (
      <div className={styles.actions}>
        <button
          type='button'
          className='btn btn-primary btn-sm'
          onClick={p.onReopen}
          {...testId('fp-discard-open')}
        >
          {t('forgedprovenance.chooseLost')}
        </button>
      </div>
    )
  }
  if (p.appraising) {
    return (
      <p className={styles.hint}>
        {t('forgedprovenance.pickStack', { count: revealsLeft(state) })}
      </p>
    )
  }
  if (!p.placing && !p.bidding) return null
  const lo = minBid(state)
  const hi = tableTotal(state)
  return (
    <div className={styles.actions} {...testId('fp-controls')}>
      {p.placing && (
        <button
          type='button'
          className='btn btn-primary btn-sm'
          disabled={p.chosen === null || p.pending}
          onClick={p.onPlace}
          {...testId('fp-place')}
        >
          {p.chosen === null
            ? t(p.opening ? 'forgedprovenance.pickCrate' : 'forgedprovenance.pickToAdd')
            : t(p.opening ? 'forgedprovenance.placeTile' : 'forgedprovenance.addTile', {
                tile: t(`forgedprovenance.tiles.${p.chosen}`),
              })}
        </button>
      )}
      {p.bidding && (
        <span className={styles.bidGroup}>
          <label className={styles.bidLabel} htmlFor={amountId}>
            {t('forgedprovenance.bidAmount')}
          </label>
          <input
            id={amountId}
            className={styles.bidInput}
            type='number'
            inputMode='numeric'
            min={lo}
            max={hi}
            value={p.amountText}
            disabled={p.pending}
            onChange={e => p.onAmount(e.target.value)}
            {...testId('fp-bid-amount')}
          />
          <button
            type='button'
            className='btn btn-primary btn-sm'
            disabled={!p.canBid}
            onClick={p.onBid}
            {...testId('fp-bid')}
          >
            {state.phase === 'bidding'
              ? t('forgedprovenance.raiseTo', { count: p.bidAmount })
              : t('forgedprovenance.openAt', { count: p.bidAmount })}
          </button>
          {state.phase === 'bidding' && (
            <button
              type='button'
              className='btn btn-ghost btn-sm'
              disabled={p.pending}
              onClick={p.onPass}
              {...testId('fp-pass')}
            >
              {t('forgedprovenance.pass')}
            </button>
          )}
          <span className={styles.hint}>
            {t('forgedprovenance.bidRange', { min: lo, max: hi })}
          </span>
        </span>
      )}
      {p.bidding && state.phase === 'placement' && p.handEmpty && (
        <span className={styles.hint}>{t('forgedprovenance.mustBid')}</span>
      )}
    </div>
  )
}

// ---------------------------------------------------------------------------
// Status line (live region)
// ---------------------------------------------------------------------------

function StatusLine({
  t,
  state,
  me,
  currentPlayerId,
  isOwnTurn,
  gameOver,
  placedTile,
  phase,
  spectator,
  name,
}: {
  t: TFunction
  state: ForgedProvenanceState
  me: string
  currentPlayerId: string
  isOwnTurn: boolean
  gameOver: boolean
  placedTile: Tile | null
  phase: SimultaneousPhase | null
  spectator: boolean
  name: Name
}) {
  let turn = ''
  const who = name(currentPlayerId)
  if (gameOver) turn = endLine(t, state, name)
  else if (state.phase === 'opening') {
    const waiting = phase?.pending.length ?? 0
    if (isOwnTurn) turn = t('forgedprovenance.yourOpening')
    else if (placedTile)
      turn = t('forgedprovenance.placedWaiting', {
        tile: t(`forgedprovenance.tiles.${placedTile}`),
        count: waiting,
      })
    else turn = t('forgedprovenance.openingWaiting', { count: waiting })
  } else if (state.phase === 'placement') {
    turn = isOwnTurn
      ? t('forgedprovenance.yourPlacement')
      : t('forgedprovenance.placementOf', { name: who })
  } else if (state.phase === 'bidding') {
    turn = isOwnTurn
      ? t('forgedprovenance.yourRaise', { count: state.bid, name: name(state.bidder) })
      : t('forgedprovenance.raiseOf', { name: who, count: state.bid })
  } else if (state.phase === 'appraisal') {
    turn = isOwnTurn
      ? t('forgedprovenance.yourAppraisal', { count: revealsLeft(state), bid: state.bid })
      : t('forgedprovenance.appraisalOf', {
          name: name(state.appraiser),
          bid: state.bid,
          count: revealsLeft(state),
        })
  } else if (state.phase === 'discard') {
    turn = isOwnTurn
      ? t('forgedprovenance.yourDiscard')
      : t('forgedprovenance.discardOf', { name: who })
  } else if (state.phase === 'choose_starter') {
    turn = isOwnTurn
      ? t('forgedprovenance.yourStarterChoice')
      : t('forgedprovenance.starterChoiceOf', { name: who })
  }
  return (
    <div className={styles.status} aria-live='polite' {...testId('fp-status')}>
      {turn && <span className={styles.turn}>{turn}</span>}
      <LastEvent t={t} state={state} me={me} spectator={spectator} name={name} />
    </div>
  )
}

/** The latest public event: the last reveal, the last call or the last appraisal. */
function LastEvent({
  t,
  state,
  me,
  spectator,
  name,
}: {
  t: TFunction
  state: ForgedProvenanceState
  me: string
  spectator: boolean
  name: Name
}) {
  let line = ''
  const reveal = state.reveals[state.reveals.length - 1]
  const call = state.bids[state.bids.length - 1]
  const last = state.last_appraisal
  if (state.phase === 'appraisal' && reveal) {
    line = t('forgedprovenance.revealedLine', {
      name: name(state.appraiser),
      owner: name(reveal.owner),
      tile: t(`forgedprovenance.tiles.${reveal.tile}`),
    })
  } else if (call && state.phase === 'bidding') {
    line =
      call.amount > 0
        ? t('forgedprovenance.bidLine', { name: name(call.player), count: call.amount })
        : t('forgedprovenance.passLine', { name: name(call.player) })
  } else if (last) {
    // Until the next round's first call, the last appraisal stays the news.
    line = appraisalLine(t, last, me, spectator, name)
  }
  if (!line) return null
  return (
    <span className={styles.lastAction} {...testId('fp-last-action')}>
      {line}
    </span>
  )
}

/** A crate the viewer lost at random, not yet closed. @package */
export interface LostCrateReveal {
  key: string
  tile: Tile
  /** Whose Cursed Forgery stopped the appraisal. */
  forgeryOwner: string
}

/**
 * The crate the viewer lost at random in the last appraisal, or null. A loss
 * the viewer chose themselves (their own Cursed Forgery) reveals nothing new.
 * @package
 */
export function lostCrateRevealOf(
  state: ForgedProvenanceState,
  viewerId: string,
): LostCrateReveal | null {
  const last = state.last_appraisal
  if (!last?.lost || last.appraiser !== viewerId || !last.forgery_owner) return null
  if (last.forgery_owner === viewerId) return null
  const tile = last.lost_tile
  if (tile !== 'relic' && tile !== 'forgery') return null
  return { key: `lost:${last.round}`, tile, forgeryOwner: last.forgery_owner }
}

/** How an appraisal ended, in words. The lost tile is named only to its loser. @package */
export function appraisalLine(
  t: TFunction,
  last: NonNullable<ForgedProvenanceState['last_appraisal']>,
  me: string,
  spectator: boolean,
  name: Name,
): string {
  const parts: string[] = []
  if (last.success) {
    parts.push(t('forgedprovenance.successLine', { name: name(last.appraiser), count: last.bid }))
  } else {
    parts.push(
      t('forgedprovenance.failLine', {
        name: name(last.appraiser),
        owner: name(last.forgery_owner),
      }),
    )
    if (last.lost) {
      parts.push(
        !spectator && last.appraiser === me && last.lost_tile
          ? t(`forgedprovenance.youLost.${last.lost_tile}`)
          : t('forgedprovenance.lostLine', { name: name(last.appraiser) }),
      )
    }
    if (last.eliminated)
      parts.push(t('forgedprovenance.eliminatedLine', { name: name(last.appraiser) }))
  }
  return parts.join(' ')
}
