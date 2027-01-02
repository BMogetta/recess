import type { TFunction } from 'i18next'
import { AnimatePresence } from 'motion/react'
import { type CSSProperties, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useGameSounds } from '@/lib/sfx'
import { type Announcement, SeatAnnouncement, SeatAnnouncements } from '@/ui/announcements'
import { Avatar, avatarFromList } from '@/ui/avatar'
import {
  type CardEntry,
  CardHand,
  CardPile,
  CardTable,
  HandSortMenu,
  TableCard,
  useHandOrder,
} from '@/ui/cards'
import { HintMarker, hintTargetClass, useHintsEnabled } from '@/ui/hints'
import { GameTable, TableNotes, useFloatingHeight } from '@/ui/layout'
import { SeatReaction } from '@/ui/reactions'
import { SeatTarget, SeatTargetingProvider, type SeatTargetOption } from '@/ui/seats'
import { useGameHotkeys } from '@/ui/shortcuts'
import { BoardStage } from '@/ui/stage'
import { testId } from '@/utils/testId'
import { BUREAUCRACY_HOTKEYS } from '../shortcuts'
import styles from './Bureaucracy.module.css'
import { CardBack } from './CardBack'
import { DOSSIER_ART, tintColor } from './cardData'
import { DossierFace } from './DossierFace'
import { DossierGlyph } from './DossierGlyph'
import { endLine } from './endLine'
import { BU_SORT_KEYS, BU_SORT_MODES } from './handSort'
import { LiabilityTray } from './LiabilityTray'
import {
  declaredType,
  judgePayload,
  LOOK_PAYLOAD,
  offerPayload,
  oneAway,
  opponentsOf,
  passOnPayload,
  type Resolution,
  type Round,
  uninvolved,
  unplacedCopies,
} from './logic'
import { bureaucracySoundEvents, bureaucracySounds } from './sounds'
import { CITY_LEDGER } from './tableMaterial'
import {
  type BureaucracyState,
  DOSSIER_TYPES,
  type Dossier,
  type DossierType,
  isDossierType,
  type PlayerInfo,
} from './types'

/**
 * A Bureaucracy hand can hold a dozen cards, so the outer ones would drop far
 * below the table with the default arc of the fan. A flatter arc keeps them
 * on screen.
 */
const HAND_ARC = 1.2

interface Props {
  state: BureaucracyState
  currentPlayerId: string
  localPlayerId: string
  /** May return a promise of whether the server accepted the move. */
  onMove: (payload: Record<string, unknown>) => Promise<boolean> | undefined
  disabled: boolean
  isOver: boolean
  players?: PlayerInfo[]
}

type Name = (id: string) => string

const renderBack = () => <CardBack />

/** Anchor of a player's hand: the own fan or an opponent's pile. */
function handAnchor(playerId: string): string {
  return `bu:hand:${playerId}`
}

/** Bureaucracy renderer. @package */
export function Bureaucracy({
  state,
  currentPlayerId,
  localPlayerId,
  onMove,
  disabled,
  isOver,
  players = [],
}: Props) {
  const { t } = useTranslation()
  useGameSounds(bureaucracySounds, state, bureaucracySoundEvents)
  const isSpectator = !state.players.includes(localPlayerId)
  const gameOver = isOver || state.phase === 'over'
  const isOwnTurn = !isSpectator && !gameOver && currentPlayerId === localPlayerId
  // The page disables the renderer while a move is in flight, so it is still
  // the own turn even when the player cannot act.
  const canAct = isOwnTurn && !disabled
  const round = state.round
  const hints = useHintsEnabled() && !isSpectator && !gameOver

  const [selected, setSelected] = useState<string | null>(null)
  const [target, setTarget] = useState<string | null>(null)
  const [declared, setDeclared] = useState<DossierType | null>(null)
  const [pending, setPending] = useState(false)
  const [statusRef, statusHeight] = useFloatingHeight<HTMLDivElement>()

  // Every server step (a pass, a look, a verdict) invalidates what the
  // player was composing.
  // biome-ignore lint/correctness/useExhaustiveDependencies: reset on every server step
  useEffect(() => {
    setSelected(null)
    setTarget(null)
    setDeclared(null)
    setPending(false)
  }, [state.phase, state.rounds_played, round?.chain.length, currentPlayerId])

  const name: Name = id =>
    id === localPlayerId
      ? t('bureaucracy.you')
      : (players.find(p => p.id === id)?.username ?? id.slice(0, 8))
  const typeName = (type: string) => (isDossierType(type) ? t(`bureaucracy.types.${type}`) : type)
  const seats = isSpectator ? state.players : opponentsOf(state.players, localPlayerId)
  const self = isSpectator ? null : localPlayerId

  const offering = canAct && state.phase === 'offer'
  const responding = canAct && state.phase === 'respond'
  const passing = canAct && state.phase === 'pass_on'
  const composing = offering || passing
  const targets = offering ? seats : passing ? uninvolved(state, localPlayerId) : []
  const canLook = responding && uninvolved(state, localPlayerId).length > 0

  const hand = state.hands[localPlayerId] ?? []
  const selectedCard = hand.find(c => entryId(c) === selected) ?? null
  const sendCard: Dossier | null = offering ? selectedCard : passing ? (round?.card ?? null) : null
  // A target who left since it was picked no longer counts, and the only
  // possible recipient is picked already.
  const recipient =
    target !== null && targets.includes(target) ? target : targets.length === 1 ? targets[0] : null
  const canSend =
    composing && !pending && sendCard !== null && recipient !== null && declared !== null

  async function send(payload: Record<string, unknown>) {
    if (!canAct || pending) return
    setPending(true)
    const ok = await onMove(payload)
    if (ok === false) setPending(false)
  }
  function submit() {
    if (!canSend || !sendCard || !recipient || !declared) return
    send(
      offering
        ? offerPayload(sendCard.id, recipient, declared)
        : passOnPayload(recipient, declared),
    )
  }

  // Hints: a hand card whose type would sanction an opponent, a recipient one
  // away from a sanction of the card's type, and a declaration that no
  // unplaced copy can back.
  const sanctionTargets = (type: DossierType) => seats.filter(p => oneAway(state, p, type))
  const decl = declaredType(round)
  const surelyFalse =
    hints && responding && decl !== null && unplacedCopies(state, localPlayerId, decl) === 0

  const entries: CardEntry<Dossier>[] = hand.map(c => {
    const victims = offering && hints ? sanctionTargets(c.type) : []
    return {
      id: entryId(c),
      data: c,
      hint: victims.length > 0,
      label: [
        typeName(c.type),
        victims.length > 0
          ? t('bureaucracy.hints.couldSanction', { names: victims.map(name).join(', ') })
          : '',
      ]
        .filter(Boolean)
        .join('. '),
    }
  })
  const handOrder = useHandOrder('bureaucracy', entries, BU_SORT_KEYS, BU_SORT_MODES)

  useGameHotkeys('bureaucracy', [
    { hotkey: BUREAUCRACY_HOTKEYS['bureaucracy.send'], run: submit, enabled: canSend },
    {
      hotkey: BUREAUCRACY_HOTKEYS['bureaucracy.judgeTrue'],
      run: () => send(judgePayload(true)),
      enabled: responding && !pending,
    },
    {
      hotkey: BUREAUCRACY_HOTKEYS['bureaucracy.judgeFalse'],
      run: () => send(judgePayload(false)),
      enabled: responding && !pending,
    },
    {
      hotkey: BUREAUCRACY_HOTKEYS['bureaucracy.look'],
      run: () => send(LOOK_PAYLOAD),
      enabled: canLook && !pending,
    },
  ])

  const notes = (
    <TableNotes label={t('bureaucracy.notes')} tid='bu-notes'>
      <p className={styles.note}>{t('bureaucracy.noteGoal')}</p>
      <p className={styles.note}>{t('bureaucracy.noteJudge')}</p>
      <p className={styles.note}>{t('bureaucracy.notePass')}</p>
      {state.removed_count > 0 && (
        <p className={styles.note}>
          {t('bureaucracy.noteRemoved', { count: state.removed_count })}
        </p>
      )}
    </TableNotes>
  )

  const respondActions = responding ? (
    <div className={styles.actions} {...testId('bu-respond')}>
      <button
        type='button'
        className='btn btn-primary btn-sm'
        disabled={pending}
        onClick={() => send(judgePayload(true))}
        {...testId('bu-judge-true')}
      >
        {t('bureaucracy.judgeTrue')}
      </button>
      <span className={surelyFalse ? `${styles.hinted} ${hintTargetClass}` : styles.hinted}>
        <button
          type='button'
          className='btn btn-primary btn-sm'
          disabled={pending}
          aria-label={
            surelyFalse
              ? `${t('bureaucracy.judgeFalse')}. ${t('bureaucracy.hints.surelyFalse', { type: typeName(round?.declared ?? '') })}`
              : undefined
          }
          onClick={() => send(judgePayload(false))}
          {...testId('bu-judge-false')}
        >
          {t('bureaucracy.judgeFalse')}
        </button>
        {surelyFalse && <HintMarker kind='win' />}
      </span>
      <button
        type='button'
        className='btn btn-ghost btn-sm'
        disabled={pending || !canLook}
        title={canLook ? undefined : t('bureaucracy.mustJudge')}
        onClick={() => send(LOOK_PAYLOAD)}
        {...testId('bu-look')}
      >
        {t('bureaucracy.look')}
      </button>
      {!canLook && <span className={styles.hint}>{t('bureaucracy.mustJudge')}</span>}
    </div>
  ) : composing ? (
    <p className={styles.hint}>
      {offering && !selectedCard ? t('bureaucracy.pickCard') : t('bureaucracy.pickSeat')}
    </p>
  ) : undefined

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
          currentPlayerId={currentPlayerId}
          isOwnTurn={isOwnTurn}
          gameOver={gameOver}
          name={name}
          typeName={typeName}
        />
        {respondActions}
      </div>
    </div>
  )

  const composer = composing ? (
    <fieldset
      className={styles.composer}
      aria-label={t(offering ? 'bureaucracy.composeOffer' : 'bureaucracy.composePass')}
      {...testId('bu-composer')}
    >
      <legend className={styles.composerTitle}>
        {passing && round?.card
          ? t('bureaucracy.youLooked', { type: typeName(round.card.type) })
          : t('bureaucracy.composeOffer')}
      </legend>
      <fieldset className={styles.declareGrid} aria-label={t('bureaucracy.declare')}>
        {DOSSIER_TYPES.map(type => (
          <button
            key={type}
            type='button'
            className={styles.declareChoice}
            style={{ '--bu-tint': tintColor(DOSSIER_ART[type].tint) } as CSSProperties}
            aria-pressed={declared === type}
            disabled={pending}
            onClick={() => setDeclared(declared === type ? null : type)}
            {...testId(`bu-declare-${type}`)}
          >
            <span className={styles.declareGlyph}>
              <DossierGlyph glyph={DOSSIER_ART[type].glyph} />
            </span>
            {typeName(type)}
          </button>
        ))}
      </fieldset>
      <button
        type='button'
        className='btn btn-primary btn-sm'
        disabled={!canSend}
        onClick={submit}
        {...testId('bu-send')}
      >
        {recipient && declared
          ? t('bureaucracy.sendTo', { name: name(recipient), type: typeName(declared) })
          : t('bureaucracy.send')}
      </button>
    </fieldset>
  ) : null

  // The recipient is picked at the table: every opponent's seat, the ones
  // the card already went through blocked when it is passed on.
  const targeting = composing
    ? {
        seats: Object.fromEntries(
          seats.map((p): [string, SeatTargetOption] => {
            if (!targets.includes(p)) {
              return [
                p,
                {
                  available: false,
                  reason: 'out',
                  label: t('bureaucracy.seatInvolved', { name: name(p) }),
                },
              ]
            }
            const lethal = hints && sendCard !== null && oneAway(state, p, sendCard.type)
            const action = t('bureaucracy.targetAction', { name: name(p) })
            return [
              p,
              lethal
                ? {
                    available: true,
                    hint: 'win',
                    label: `${action}. ${t('bureaucracy.hints.wouldSanction')}`,
                  }
                : { available: true, label: action },
            ]
          }),
        ),
        selected: recipient,
        onPick: (p: string) => {
          if (!pending) setTarget(p === target ? null : p)
        },
      }
    : null

  return (
    <CardTable>
      <SeatTargetingProvider value={targeting}>
        <SeatAnnouncements
          items={declarations(
            state,
            t,
            id => (id === localPlayerId ? t('game.announce.you') : name(id)),
            name,
            typeName,
          )}
        >
          <GameTable
            tid='bu-board'
            material={CITY_LEDGER}
            top={
              <section
                className={styles.seats}
                data-count={seats.length}
                aria-label={t('bureaucracy.opponents')}
              >
                {seats.map(p => (
                  <SeatTarget key={p} playerId={p}>
                    <Seat
                      t={t}
                      state={state}
                      playerId={p}
                      info={players.find(i => i.id === p)}
                      current={p === currentPlayerId && !gameOver}
                      targeted={recipient === p}
                      name={name}
                    />
                  </SeatTarget>
                ))}
              </section>
            }
            board={
              <BoardStage
                label={t('bureaucracy.desk')}
                maxFitScale={1.6}
                maxZoom={3}
                insets={{ bottom: statusHeight }}
                tid='bu-stage'
              >
                <Desk t={t} state={state} name={name} typeName={typeName} />
              </BoardStage>
            }
            overlay={composer}
            objects={
              state.removed_count > 0 ? (
                <div>
                  <div className={styles.removed} {...testId('bu-removed')}>
                    <span aria-hidden='true'>
                      <CardPile count={state.removed_count} size='sm' renderBack={renderBack} />
                    </span>
                    <span className={styles.removedLabel}>
                      {t('bureaucracy.removed', { count: state.removed_count })}
                    </span>
                  </div>
                </div>
              ) : undefined
            }
            bottom={
              self === null ? (
                <section
                  className={styles.seat}
                  data-spectator=''
                  aria-label={t('game.spectating')}
                >
                  <div className={styles.seatInfo}>{statusBar}</div>
                </section>
              ) : (
                <section
                  className={styles.seat}
                  data-current={(currentPlayerId === self && !gameOver) || undefined}
                  aria-label={t('bureaucracy.yourDesk')}
                  {...testId('bu-own-seat')}
                >
                  <div className={styles.seatInfo}>
                    {statusBar}
                    <div className={styles.plate}>
                      <SeatAnnouncement playerId={self} standalone={true} />
                      <span className={styles.playerName}>
                        {currentPlayerId === self && !gameOver && (
                          <span className={styles.turnMarker} aria-hidden='true'>
                            ▶
                          </span>
                        )}
                        {t('bureaucracy.yourTray')}
                      </span>
                      <LiabilityTray
                        cards={state.trays[self] ?? []}
                        owner={t('bureaucracy.yourOwner')}
                        tid='bu-tray-self'
                      />
                    </div>
                  </div>
                  <div className={styles.handArea}>
                    <CardHand
                      cards={handOrder.cards}
                      renderCard={(c, entry) => (
                        <DossierFace type={c.type} selected={entry.id === selected} />
                      )}
                      renderBack={renderBack}
                      label={t('bureaucracy.yourHand', { count: hand.length })}
                      selectedId={offering ? selected : null}
                      onSelect={entry => {
                        if (!offering) return
                        setSelected(entry && entry.id !== selected ? entry.id : null)
                      }}
                      inactive={!offering || pending}
                      arc={HAND_ARC}
                      anchorName={handAnchor(self)}
                      emptyLabel={t('bureaucracy.handEmpty')}
                      onReorder={handOrder.reorder}
                      movedLabel={(position, count) =>
                        t('game.handSort.moved', { position, count })
                      }
                      reorderHint={t('game.handSort.reorderNote')}
                      toolbar={
                        <HandSortMenu
                          mode={handOrder.mode}
                          modes={handOrder.modes}
                          onChange={handOrder.setMode}
                          labels={{ drawn: t('bureaucracy.sortFiled') }}
                        />
                      }
                    />
                  </div>
                </section>
              )
            }
          />
        </SeatAnnouncements>
      </SeatTargetingProvider>
    </CardTable>
  )
}

/**
 * What the players said out loud this round and at the last verdict: each
 * pass declares a type to its recipient, and the judge calls it true or
 * false. Keys follow the round and the pass, so a line is never said twice.
 * @package
 */
export function declarations(
  state: BureaucracyState,
  t: TFunction,
  addressee: Name,
  name: Name,
  typeName: (type: string) => string,
): Announcement[] {
  const out: Announcement[] = []
  const passes = (number: number, chain: Round['chain']) => {
    chain.forEach((pass, i) => {
      out.push({
        key: `${number}:${i}`,
        playerId: pass.from,
        name: name(pass.from),
        text: t('bureaucracy.announce.pass', {
          name: addressee(pass.to),
          type: typeName(pass.declared),
        }),
      })
    })
  }
  const last = state.last_round
  if (last) {
    passes(last.number, last.chain)
    out.push({
      key: `${last.number}:verdict`,
      playerId: last.judge,
      name: name(last.judge),
      text: t(
        last.verdict === 'true' ? 'bureaucracy.announce.true' : 'bureaucracy.announce.false',
        {
          type: typeName(last.declared),
        },
      ),
    })
  }
  if (state.round) passes(state.round.number, state.round.chain)
  return out
}

/** Hand card id: the server's card id, stable for the session. */
function entryId(c: Dossier): string {
  return `bu-${c.id}`
}

// ---------------------------------------------------------------------------
// Seats
// ---------------------------------------------------------------------------

function Seat({
  t,
  state,
  playerId,
  info,
  current,
  targeted,
  name,
}: {
  t: TFunction
  state: BureaucracyState
  playerId: string
  info?: PlayerInfo
  current: boolean
  targeted: boolean
  name: Name
}) {
  const round = state.round
  const holding = round?.receiver === playerId
  const involved = !holding && (round?.involved.includes(playerId) ?? false)
  const count = state.hand_counts[playerId] ?? 0
  return (
    <section
      className={styles.opponent}
      data-current={current || undefined}
      data-target={targeted || undefined}
      aria-label={t('bureaucracy.seatOf', { name: name(playerId) })}
      {...testId(`bu-seat-${playerId}`)}
    >
      <header className={styles.opponentHeader}>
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
        {holding && <span className={styles.role}>{t('bureaucracy.holding')}</span>}
        {involved && <span className={styles.role}>{t('bureaucracy.involved')}</span>}
      </header>
      <div className={styles.opponentBody}>
        <span className={styles.pile}>
          <span aria-hidden='true'>
            <CardPile
              count={count}
              size='sm'
              anchorName={handAnchor(playerId)}
              renderBack={renderBack}
            />
          </span>
          <span className={styles.pileCount}>{t('bureaucracy.handCount', { count })}</span>
        </span>
        <LiabilityTray
          cards={state.trays[playerId] ?? []}
          owner={name(playerId)}
          tid={`bu-tray-${playerId}`}
        />
      </div>
    </section>
  )
}

// ---------------------------------------------------------------------------
// The desk: the card in play, its declarations and the last verdict
// ---------------------------------------------------------------------------

function Desk({
  t,
  state,
  name,
  typeName,
}: {
  t: TFunction
  state: BureaucracyState
  name: Name
  typeName: (type: string) => string
}) {
  const round = state.round
  const last = state.last_round
  // The card keeps its id from its round to its reveal, so it flips in place.
  const cardKey = round ? round.number : (last?.number ?? 0)
  const visible: Dossier | null = round ? (round.card ?? null) : (last?.card ?? null)
  const showCard = round !== null || last !== null
  return (
    <div className={styles.desk} {...testId('bu-desk')}>
      <div className={styles.deskCard}>
        <AnimatePresence mode='popLayout' initial={false}>
          {showCard ? (
            <TableCard
              key={cardKey}
              id={`bu-round-${cardKey}`}
              front={visible ? <DossierFace type={visible.type} /> : <CardBack />}
              back={<CardBack />}
              faceDown={visible === null}
              enterFrom={round ? handAnchor(round.starter) : undefined}
              label={visible ? typeName(visible.type) : t('bureaucracy.hiddenDossier')}
            />
          ) : (
            <span key='empty' className={styles.emptySlot} aria-hidden='true' />
          )}
        </AnimatePresence>
      </div>
      <div className={styles.deskInfo}>
        {round ? (
          <RoundView t={t} round={round} name={name} typeName={typeName} />
        ) : last ? (
          <ResolutionView t={t} last={last} name={name} typeName={typeName} />
        ) : (
          <p className={styles.deskIdle}>{t('bureaucracy.deskIdle')}</p>
        )}
      </div>
    </div>
  )
}

function DeclaredStamp({ type, label }: { type: string; label: string }) {
  if (!isDossierType(type)) return <span className={styles.declared}>{label}</span>
  return (
    <span
      className={styles.declared}
      style={{ '--bu-tint': tintColor(DOSSIER_ART[type].tint) } as CSSProperties}
    >
      <span className={styles.declaredGlyph}>
        <DossierGlyph glyph={DOSSIER_ART[type].glyph} />
      </span>
      {label}
    </span>
  )
}

function RoundView({
  t,
  round,
  name,
  typeName,
}: {
  t: TFunction
  round: Round
  name: Name
  typeName: (type: string) => string
}) {
  return (
    <section aria-label={t('bureaucracy.roundN', { n: round.number })} {...testId('bu-round')}>
      <h3 className={styles.deskTitle}>{t('bureaucracy.roundN', { n: round.number })}</h3>
      <p className={styles.deskLine}>
        {t('bureaucracy.declaredBy', { name: name(round.sender) })}{' '}
        <DeclaredStamp type={round.declared} label={typeName(round.declared)} />
      </p>
      <ol className={styles.chain} aria-label={t('bureaucracy.chain')}>
        {round.chain.map((pass, i) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: passes are positional and append only
          <li key={i} className={styles.chainStep}>
            {t('bureaucracy.passLine', {
              from: name(pass.from),
              to: name(pass.to),
              type: typeName(pass.declared),
            })}
          </li>
        ))}
      </ol>
      {round.seen_by.length > 1 && (
        <p className={styles.deskNote}>
          {t('bureaucracy.lookedList', { names: round.seen_by.slice(1).map(name).join(', ') })}
        </p>
      )}
    </section>
  )
}

function ResolutionView({
  t,
  last,
  name,
  typeName,
}: {
  t: TFunction
  last: Resolution
  name: Name
  typeName: (type: string) => string
}) {
  return (
    <section aria-label={t('bureaucracy.lastRound')} {...testId('bu-last-round')}>
      <h3 className={styles.deskTitle}>{t('bureaucracy.roundN', { n: last.number })}</h3>
      <p className={styles.deskLine}>{verdictLine(t, last, name, typeName)}</p>
      <p className={styles.deskLine} data-correct={last.correct}>
        {t(last.correct ? 'bureaucracy.verdictRight' : 'bureaucracy.verdictWrong', {
          taker: name(last.taker),
        })}
      </p>
    </section>
  )
}

function verdictLine(t: TFunction, last: Resolution, name: Name, typeName: (s: string) => string) {
  return t(last.verdict === 'true' ? 'bureaucracy.saidTrue' : 'bureaucracy.saidFalse', {
    judge: name(last.judge),
    declared: typeName(last.declared),
    actual: typeName(last.card.type),
  })
}

// ---------------------------------------------------------------------------
// Status line (live region)
// ---------------------------------------------------------------------------

function StatusLine({
  t,
  state,
  currentPlayerId,
  isOwnTurn,
  gameOver,
  name,
  typeName,
}: {
  t: TFunction
  state: BureaucracyState
  currentPlayerId: string
  isOwnTurn: boolean
  gameOver: boolean
  name: Name
  typeName: (type: string) => string
}) {
  const round = state.round
  let turn = ''
  if (gameOver) turn = endLine(t, state, name, typeName)
  else if (state.phase === 'offer') {
    turn = isOwnTurn
      ? t('bureaucracy.yourOffer')
      : t('bureaucracy.offerOf', { name: name(currentPlayerId) })
  } else if (state.phase === 'respond') {
    turn = isOwnTurn
      ? t('bureaucracy.yourResponse', { type: typeName(round?.declared ?? '') })
      : t('bureaucracy.responseOf', { name: name(currentPlayerId) })
  } else if (state.phase === 'pass_on') {
    turn = isOwnTurn
      ? t('bureaucracy.yourPass')
      : t('bureaucracy.passOf', { name: name(currentPlayerId) })
  }
  let last = ''
  if (round) {
    const pass = round.chain[round.chain.length - 1]
    if (state.phase === 'pass_on') {
      last = t('bureaucracy.lookedAt', { name: name(round.receiver) })
    } else if (pass) {
      last = t('bureaucracy.passLine', {
        from: name(pass.from),
        to: name(pass.to),
        type: typeName(pass.declared),
      })
    }
  } else if (state.last_round) {
    const lr = state.last_round
    last = `${verdictLine(t, lr, name, typeName)} ${t(
      lr.correct ? 'bureaucracy.verdictRight' : 'bureaucracy.verdictWrong',
      { taker: name(lr.taker) },
    )}`
  }
  return (
    <div className={styles.status} aria-live='polite' {...testId('bu-status')}>
      {turn && <span className={styles.turn}>{turn}</span>}
      {last && (
        <span className={styles.lastAction} {...testId('bu-last-action')}>
          {last}
        </span>
      )}
    </div>
  )
}
