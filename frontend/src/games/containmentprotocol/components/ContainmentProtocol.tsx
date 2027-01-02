import type { TFunction } from 'i18next'
import { AnimatePresence } from 'motion/react'
import { type ReactNode, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useGameSounds } from '@/lib/sfx'
import { type Announcement, SeatAnnouncements } from '@/ui/announcements'
import { Avatar, avatarFromList } from '@/ui/avatar'
import { CardPile, CardTable, TableCard, useHandHotkeys } from '@/ui/cards'
import { useHintsEnabled } from '@/ui/hints'
import { GameTable, TableNotes, useFloatingHeight } from '@/ui/layout'
import { SeatReaction } from '@/ui/reactions'
import { SeatTarget, SeatTargetingProvider } from '@/ui/seats'
import { useGameHotkeys } from '@/ui/shortcuts'
import { BoardStage } from '@/ui/stage'
import { testId } from '@/utils/testId'
import { CONTAINMENT_PROTOCOL_HOTKEYS } from '../shortcuts'
import { CardBack } from './CardBack'
import styles from './ContainmentProtocol.module.css'
import {
  canDiscard,
  clueOptions,
  cluePayload,
  discardPayload,
  groupDiscard,
  isPlayable,
  knownPlayable,
  playPayload,
  teamRatingKey,
  turnOrder,
} from './logic'
import { ModuleCard, ModuleKnowledge } from './ModuleCard'
import { SupplyToken } from './SupplyToken'
import { containmentProtocolSoundEvents, containmentProtocolSounds } from './sounds'
import { BLUEPRINT_SHEET } from './tableMaterial'
import type { ClueChoice, ContainmentProtocolState, HandCard, PlayerInfo } from './types'

interface Props {
  state: ContainmentProtocolState
  currentPlayerId: string
  localPlayerId: string
  /** May return a promise of whether the server accepted the move. */
  onMove: (payload: Record<string, unknown>) => Promise<boolean> | undefined
  disabled: boolean
  isOver: boolean
  players?: PlayerInfo[]
}

const renderBack = () => <CardBack />

/** Containment Protocol renderer. @package */
export function ContainmentProtocol({
  state,
  currentPlayerId,
  localPlayerId,
  onMove,
  disabled,
  isOver,
  players = [],
}: Props) {
  const { t } = useTranslation()
  useGameSounds(containmentProtocolSounds, state, containmentProtocolSoundEvents)
  const isSpectator = !state.players.includes(localPlayerId)
  const gameOver = isOver || state.phase === 'game_over'
  const isOwnTurn = !isSpectator && !gameOver && currentPlayerId === localPlayerId
  // The page disables the renderer while a move is in flight, so it is still
  // the own turn even when the player cannot act.
  const isMyTurn = isOwnTurn && !disabled

  const [selectedCard, setSelectedCard] = useState<number | null>(null)
  const [clueTarget, setClueTarget] = useState<string | null>(null)
  const [clue, setClue] = useState<ClueChoice | null>(null)
  const [pending, setPending] = useState(false)
  const [statusRef, statusHeight] = useFloatingHeight<HTMLDivElement>()
  // Hints: teammates' cards that extend a stack now, and own cards the
  // clues prove playable.
  const hintsOn = useHintsEnabled() && !isSpectator && !gameOver

  // A new turn invalidates whatever the player was composing.
  // biome-ignore lint/correctness/useExhaustiveDependencies: reset on every server turn
  useEffect(() => {
    setSelectedCard(null)
    setClueTarget(null)
    setClue(null)
    setPending(false)
  }, [state.turn, currentPlayerId])

  const name = (id: string) =>
    id === localPlayerId
      ? t('containmentprotocol.you')
      : (players.find(p => p.id === id)?.username ?? id.slice(0, 8))
  const colorName = (c: string) => t(`containmentprotocol.colors.${c}`)
  const teammates = isSpectator ? state.players : turnOrder(state.players, localPlayerId)

  async function send(payload: Record<string, unknown>) {
    if (!isMyTurn || pending) return
    setPending(true)
    const ok = await onMove(payload)
    if (ok === false) setPending(false)
  }

  const targetHand = clueTarget ? (state.hands[clueTarget] ?? []) : []
  const options = clueOptions(targetHand)
  const preview = clue
    ? (options.find(o => ('color' in clue ? o.key === clue.color : o.key === String(clue.value)))
        ?.touched ?? [])
    : []
  const noClues = state.clues <= 0

  const notes = (
    <TableNotes label={t('containmentprotocol.sidePanel')} tid='cp-notes'>
      {!isSpectator && <p className={styles.note}>{t('containmentprotocol.ownHandHint')}</p>}
      <p className={styles.note}>{t('containmentprotocol.communicationNote')}</p>
    </TableNotes>
  )

  // The slim status bar: notes, whose turn, the last move, and the moves of
  // the own hand (or the debrief once the protocol ends).
  const statusBar = (actions?: ReactNode) => (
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
          colorName={colorName}
        />
        {/* A session the platform ended early (surrender, ready timeout) never
            reaches game_over in the game state; the platform team result
            banner covers it. */}
        {state.phase === 'game_over' && <Debrief t={t} state={state} />}
        {actions}
      </div>
    </div>
  )

  // A clue's receiver is picked at their seat (the header with their name);
  // picking the same seat again cancels the clue.
  const clueTargeting =
    isMyTurn && !noClues && !pending
      ? {
          seats: Object.fromEntries(
            teammates
              .filter(pid => pid !== localPlayerId)
              .map(pid => [
                pid,
                {
                  available: true as const,
                  label: t('containmentprotocol.targetClue', { name: name(pid) }),
                },
              ]),
          ),
          selected: clueTarget,
          onPick: (pid: string) => {
            setClueTarget(clueTarget === pid ? null : pid)
            setClue(null)
            setSelectedCard(null)
          },
        }
      : null

  return (
    <CardTable>
      <SeatTargetingProvider value={clueTargeting}>
        <SeatAnnouncements
          items={clueCalls(
            state,
            t,
            name,
            id => (id === localPlayerId ? t('game.announce.you') : name(id)),
            colorName,
          )}
        >
          <GameTable
            tid='cp-board'
            material={BLUEPRINT_SHEET}
            top={
              <section
                className={styles.teammates}
                data-count={teammates.length}
                data-hand={Math.max(4, ...teammates.map(pid => state.hands[pid]?.length ?? 0))}
                aria-label={t('containmentprotocol.teammates')}
              >
                {teammates.map(pid => {
                  const hand = state.hands[pid] ?? []
                  const isTarget = clueTarget === pid
                  const clueOption = (o: (typeof options)[number]) => {
                    const chosen =
                      clue !== null &&
                      ('color' in clue ? o.key === clue.color : o.key === String(clue.value))
                    const label =
                      'color' in o.choice
                        ? colorName(o.choice.color)
                        : t('containmentprotocol.valueN', { n: o.choice.value })
                    return (
                      <button
                        key={o.key}
                        type='button'
                        className={styles.clueOption}
                        data-color={'color' in o.choice ? o.choice.color : undefined}
                        aria-pressed={chosen}
                        disabled={o.touched.length === 0 || pending}
                        title={
                          o.touched.length === 0
                            ? t('containmentprotocol.clueTouchesNothing')
                            : undefined
                        }
                        onClick={() => setClue(chosen ? null : o.choice)}
                        {...testId(`cp-clue-${o.key}`)}
                      >
                        {label}
                      </button>
                    )
                  }
                  return (
                    <section
                      key={pid}
                      className={styles.player}
                      data-current={pid === currentPlayerId}
                      data-target={isTarget}
                      aria-label={t('containmentprotocol.handOf', { name: name(pid) })}
                      {...testId(`cp-hand-${pid}`)}
                    >
                      <SeatTarget playerId={pid} className={styles.playerBody}>
                        <header className={styles.playerHeader}>
                          <SeatReaction playerId={pid}>
                            <Avatar
                              playerId={pid}
                              spec={avatarFromList(players.find(p => p.id === pid))}
                              size='xs'
                            />
                          </SeatReaction>
                          <span className={styles.playerName}>
                            {pid === currentPlayerId && (
                              <span className={styles.turnMarker} aria-hidden='true'>
                                ▶
                              </span>
                            )}
                            {name(pid)}
                            {players.find(p => p.id === pid)?.is_bot && (
                              <span className={styles.botBadge}>{t('room.bot')}</span>
                            )}
                          </span>
                        </header>
                        <HandCards
                          hand={hand}
                          colors={state.colors}
                          lifted={c => isTarget && preview.includes(c.id)}
                          hinted={c => hintsOn && isPlayable(state.stacks, c.color, c.value)}
                          renderCard={(c, i) => (
                            <ModuleCard
                              color={c.color}
                              value={c.value}
                              knowledge={c.knowledge}
                              colors={state.colors}
                              showKnowledge={false}
                              highlighted={isTarget && preview.includes(c.id)}
                              label={withHint(
                                cardLabel(t, c, i, hand.length, colorName),
                                hintsOn && isPlayable(state.stacks, c.color, c.value)
                                  ? t('game.hints.playableNow')
                                  : '',
                              )}
                              testIdValue={`cp-card-${c.id}`}
                            />
                          )}
                        />
                      </SeatTarget>
                      {/* Opens over the felt under the hand, so it never pushes
                      the table down. */}
                      {isTarget && (
                        <fieldset
                          className={styles.cluePanel}
                          aria-label={t('containmentprotocol.cluePanel', { name: name(pid) })}
                          {...testId('cp-clue-panel')}
                        >
                          <div className={styles.clueRow} {...testId('cp-clue-colors')}>
                            {options.filter(o => 'color' in o.choice).map(clueOption)}
                          </div>
                          <div className={styles.clueRow} {...testId('cp-clue-values')}>
                            {options.filter(o => 'value' in o.choice).map(clueOption)}
                          </div>
                          <button
                            type='button'
                            className='btn btn-primary btn-sm'
                            disabled={!clue || pending}
                            onClick={() => clue && send(cluePayload(pid, clue))}
                            {...testId('cp-give-clue')}
                          >
                            {clue
                              ? t('containmentprotocol.giveClueTouching', { count: preview.length })
                              : t('containmentprotocol.pickClue')}
                          </button>
                        </fieldset>
                      )}
                    </section>
                  )
                })}
              </section>
            }
            board={
              <BoardStage
                label={t('containmentprotocol.table')}
                maxFitScale={1.5}
                maxZoom={3}
                insets={{ bottom: statusHeight }}
                tid='cp-stage'
              >
                <div className={styles.centre}>
                  <Supplies t={t} state={state} />
                  <Systems t={t} state={state} colorName={colorName} />
                  <DiscardPile t={t} state={state} colorName={colorName} />
                </div>
              </BoardStage>
            }
            objects={
              <div>
                <div className={styles.deck} {...testId('cp-deck')}>
                  {/* The pile is the anchor drawn cards fly out of; the text names it. */}
                  <span aria-hidden='true'>
                    <CardPile
                      count={state.deck_count}
                      anchorName={DECK_ANCHOR}
                      size='sm'
                      renderBack={renderBack}
                    />
                  </span>
                  <span className={styles.deckLabel}>
                    {t('containmentprotocol.deck', { count: state.deck_count })}
                  </span>
                </div>
              </div>
            }
            bottom={
              isSpectator ? (
                <section
                  className={styles.seat}
                  data-spectator=''
                  aria-label={t('game.spectating')}
                >
                  <div className={styles.seatInfo}>{statusBar()}</div>
                </section>
              ) : (
                <OwnHand
                  t={t}
                  state={state}
                  hand={state.hands[localPlayerId] ?? []}
                  isCurrent={currentPlayerId === localPlayerId && !gameOver}
                  isMyTurn={isMyTurn}
                  pending={pending}
                  hints={hintsOn}
                  selected={selectedCard}
                  onSelect={id => {
                    setSelectedCard(selectedCard === id ? null : id)
                    setClueTarget(null)
                    setClue(null)
                  }}
                  onPlay={id => send(playPayload(id))}
                  onDiscard={id => send(discardPayload(id))}
                  colorName={colorName}
                  renderStatus={statusBar}
                />
              )
            }
          />
        </SeatAnnouncements>
      </SeatTargetingProvider>
    </CardTable>
  )
}

/**
 * Every clue given, said out loud by its giver ("Scan ada: Red").
 * @package
 */
export function clueCalls(
  state: ContainmentProtocolState,
  t: TFunction,
  name: (id: string) => string,
  addressee: (id: string) => string,
  colorName: (c: string) => string,
): Announcement[] {
  return (state.clue_log ?? []).map(clue => ({
    key: `${clue.turn}`,
    playerId: clue.giver,
    name: name(clue.giver),
    text: t('containmentprotocol.announce.clue', {
      target: addressee(clue.target),
      what:
        clue.kind === 'color'
          ? colorName(clue.color)
          : t('containmentprotocol.valueN', { n: clue.value }),
    }),
  }))
}

// ---------------------------------------------------------------------------
// Pieces
// ---------------------------------------------------------------------------

type ColorName = (c: string) => string

/** Anchor of the module deck: drawn cards fly from it into a hand. */
const DECK_ANCHOR = 'cp-deck'

/**
 * A hand as kit table cards: a drawn card flies in from the deck, face-down
 * until it lands (the kit flips it), and the rest of the hand reflows. The
 * clue pips hang under each card. Reduced motion places cards instantly.
 */
function HandCards({
  hand,
  colors,
  lifted,
  hinted,
  renderCard,
}: {
  hand: HandCard[]
  colors: string[]
  lifted: (c: HandCard) => boolean
  /** Move hints: outline and badge these cards. */
  hinted?: (c: HandCard) => boolean
  renderCard: (c: HandCard, index: number) => ReactNode
}) {
  return (
    <div className={styles.cards}>
      <AnimatePresence mode='popLayout' initial={false}>
        {hand.map((c, i) => (
          <TableCard
            key={c.id}
            id={`cp-card-${c.id}`}
            className={styles.handSlot}
            enterFrom={DECK_ANCHOR}
            pose={{ y: lifted(c) ? -6 : 0 }}
            hint={hinted?.(c) ?? false}
            front={renderCard(c, i)}
            caption={<ModuleKnowledge knowledge={c.knowledge} colors={colors} />}
          />
        ))}
      </AnimatePresence>
    </div>
  )
}

/** Appends a move hint sentence to a card's accessible name. */
function withHint(label: string, hint: string): string {
  return hint ? `${label}. ${hint}` : label
}

function cardLabel(
  t: TFunction,
  c: HandCard,
  index: number,
  size: number,
  colorName: ColorName,
): string {
  const parts: string[] = []
  if (c.color && c.value)
    parts.push(t('containmentprotocol.cardFace', { color: colorName(c.color), value: c.value }))
  else parts.push(t('containmentprotocol.cardHidden', { n: index + 1 }))
  if (index === 0) parts.push(t('containmentprotocol.oldest'))
  if (index === size - 1 && size > 1) parts.push(t('containmentprotocol.newest'))
  const k = c.knowledge
  if (k.touched || k.colors.length < 5 || k.values.length < 5) {
    parts.push(
      t('containmentprotocol.knows', {
        colors: k.colors.map(colorName).join(', '),
        values: k.values.join(', '),
      }),
    )
  } else {
    parts.push(t('containmentprotocol.noClues'))
  }
  return parts.join('. ')
}

function StatusLine({
  t,
  state,
  currentPlayerId,
  isOwnTurn,
  gameOver,
  name,
  colorName,
}: {
  t: TFunction
  state: ContainmentProtocolState
  currentPlayerId: string
  isOwnTurn: boolean
  gameOver: boolean
  name: (id: string) => string
  colorName: ColorName
}) {
  const la = state.last_action
  let last = ''
  if (la) {
    const who = name(la.player_id)
    if (la.action === 'clue' && la.target) {
      const what = la.color ? colorName(la.color) : t('containmentprotocol.valueN', { n: la.value })
      last = t('containmentprotocol.last.clue', {
        who,
        target: name(la.target),
        what,
        count: la.touched?.length ?? 0,
      })
    } else if (la.card) {
      const card = t('containmentprotocol.cardFace', {
        color: colorName(la.card.color),
        value: la.card.value,
      })
      if (la.action === 'discard') last = t('containmentprotocol.last.discard', { who, card })
      else if (la.success) last = t('containmentprotocol.last.play', { who, card })
      else last = t('containmentprotocol.last.fault', { who, card })
    }
    if (la.penalty) last = `${last} ${t('containmentprotocol.last.timeout')}`
  }
  let turn = ''
  if (!gameOver) {
    turn = isOwnTurn
      ? t('containmentprotocol.yourTurn')
      : t('containmentprotocol.turnOf', { name: name(currentPlayerId) })
  }
  return (
    <div className={styles.status} aria-live='polite' {...testId('cp-status')}>
      {turn && <span className={styles.turn}>{turn}</span>}
      {last && (
        <span className={styles.lastAction} {...testId('cp-last-action')}>
          {last}
        </span>
      )}
    </div>
  )
}

function Supplies({ t, state }: { t: TFunction; state: ContainmentProtocolState }) {
  return (
    <div className={styles.supplies} {...testId('cp-supplies')}>
      <div
        className={styles.tokenGroup}
        role='img'
        aria-label={t('containmentprotocol.scanTokens', { n: state.clues, max: state.max_clues })}
        {...testId('cp-scan-tokens')}
      >
        <span className={styles.tokenLabel} aria-hidden='true'>
          {t('containmentprotocol.scan')}
        </span>
        <span className={styles.tokens} aria-hidden='true'>
          {Array.from({ length: state.max_clues }, (_, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: tokens are positional and identical
            <SupplyToken key={i} kind={i < state.clues ? 'scan-charged' : 'scan-spent'} />
          ))}
        </span>
        <span className={styles.tokenCount} aria-hidden='true'>
          {state.clues}/{state.max_clues}
        </span>
      </div>
      <div
        className={styles.tokenGroup}
        role='img'
        aria-label={t('containmentprotocol.faults', { n: state.faults, max: state.max_faults })}
        {...testId('cp-faults')}
      >
        <span className={styles.tokenLabel} aria-hidden='true'>
          {t('containmentprotocol.faultsShort')}
        </span>
        <span className={styles.tokens} aria-hidden='true'>
          {Array.from({ length: state.max_faults }, (_, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: tokens are positional and identical
            <SupplyToken key={i} kind={i < state.faults ? 'fuse-blown' : 'fuse-intact'} />
          ))}
        </span>
        <span className={styles.tokenCount} aria-hidden='true'>
          {state.faults}/{state.max_faults}
        </span>
      </div>
      {state.final_round && state.phase !== 'game_over' && (
        <div className={styles.finalRound} role='status' {...testId('cp-final-round')}>
          {t('containmentprotocol.finalRound', { count: state.final_turns_left })}
        </div>
      )}
    </div>
  )
}

function Systems({
  t,
  state,
  colorName,
}: {
  t: TFunction
  state: ContainmentProtocolState
  colorName: ColorName
}) {
  return (
    <section className={styles.systems} aria-label={t('containmentprotocol.systems')}>
      <ol className={styles.stackList}>
        {state.colors.map(c => {
          const h = state.stacks[c] ?? 0
          return (
            <li key={c} className={styles.stack} {...testId(`cp-stack-${c}`)}>
              {h > 0 ? (
                <ModuleCard
                  color={c}
                  value={h}
                  label={t('containmentprotocol.stack', { color: colorName(c), n: h })}
                />
              ) : (
                <span
                  className={styles.emptyStack}
                  data-color={c}
                  role='img'
                  aria-label={t('containmentprotocol.stack', { color: colorName(c), n: 0 })}
                />
              )}
              <span className={styles.stackName} data-color={c} aria-hidden='true'>
                {colorName(c)} {h}/5
              </span>
            </li>
          )
        })}
      </ol>
      <p className={styles.score} {...testId('cp-score')}>
        {t('containmentprotocol.score', { score: state.score, max: state.max_score })}
      </p>
    </section>
  )
}

function OwnHand({
  t,
  state,
  hand,
  isCurrent,
  isMyTurn,
  pending,
  hints,
  selected,
  onSelect,
  onPlay,
  onDiscard,
  colorName,
  renderStatus,
}: {
  t: TFunction
  state: ContainmentProtocolState
  hand: HandCard[]
  isCurrent: boolean
  isMyTurn: boolean
  pending: boolean
  /** Move hints on: mark the cards the clues prove playable. */
  hints: boolean
  selected: number | null
  onSelect: (id: number) => void
  onPlay: (id: number) => void
  onDiscard: (id: number) => void
  colorName: ColorName
  /** The table's status bar, given the hand's move buttons on the player's turn. */
  renderStatus: (actions?: ReactNode) => ReactNode
}) {
  const discardAllowed = canDiscard(state)
  // Number keys pick a card by position; confirm and discard act on it.
  useHandHotkeys(
    hand.length,
    index => onSelect(hand[index].id),
    () => isMyTurn && !pending,
  )
  useGameHotkeys('containmentprotocol', [
    {
      hotkey: CONTAINMENT_PROTOCOL_HOTKEYS['containmentprotocol.confirm'],
      run: () => selected !== null && onPlay(selected),
      enabled: isMyTurn && selected !== null && !pending,
    },
    {
      hotkey: CONTAINMENT_PROTOCOL_HOTKEYS['containmentprotocol.discard'],
      run: () => selected !== null && onDiscard(selected),
      enabled: isMyTurn && selected !== null && !pending && discardAllowed,
    },
  ])
  const actions = isMyTurn ? (
    <div className={styles.actions}>
      <button
        type='button'
        className='btn btn-primary btn-sm'
        disabled={selected === null || pending}
        onClick={() => selected !== null && onPlay(selected)}
        {...testId('cp-play')}
      >
        {t('containmentprotocol.play')}
      </button>
      <button
        type='button'
        className='btn btn-ghost btn-sm'
        disabled={selected === null || pending || !discardAllowed}
        title={discardAllowed ? undefined : t('containmentprotocol.discardFull')}
        onClick={() => selected !== null && onDiscard(selected)}
        {...testId('cp-discard')}
      >
        {t('containmentprotocol.discard')}
      </button>
      {!discardAllowed && (
        <span className={styles.hint}>{t('containmentprotocol.discardFull')}</span>
      )}
    </div>
  ) : undefined
  return (
    <section
      className={styles.seat}
      data-current={isCurrent}
      aria-label={t('containmentprotocol.yourHand')}
      {...testId('cp-own-hand')}
    >
      <div className={styles.seatInfo}>
        {renderStatus(actions)}
        <header className={styles.plate}>
          <span className={styles.playerName}>
            {isCurrent && (
              <span className={styles.turnMarker} aria-hidden='true'>
                ▶
              </span>
            )}
            {t('containmentprotocol.yourHand')}
          </span>
        </header>
      </div>
      <div className={styles.handArea}>
        <HandCards
          hand={hand}
          colors={state.colors}
          lifted={c => selected === c.id}
          hinted={c => hints && knownPlayable(state.stacks, c)}
          renderCard={(c, i) => (
            <ModuleCard
              color={c.color}
              value={c.value}
              knowledge={c.knowledge}
              colors={state.colors}
              showKnowledge={false}
              selected={selected === c.id}
              label={withHint(
                cardLabel(t, c, i, hand.length, colorName),
                hints && knownPlayable(state.stacks, c) ? t('game.hints.knownPlayable') : '',
              )}
              onClick={isMyTurn ? () => onSelect(c.id) : undefined}
              disabled={pending}
              testIdValue={`cp-own-card-${c.id}`}
            />
          )}
        />
      </div>
    </section>
  )
}

function DiscardPile({
  t,
  state,
  colorName,
}: {
  t: TFunction
  state: ContainmentProtocolState
  colorName: ColorName
}) {
  const groups = groupDiscard(state.discard, state.colors)
  return (
    <section
      className={styles.discard}
      aria-label={t('containmentprotocol.discardPile')}
      {...testId('cp-discard-pile')}
    >
      <h3 className={styles.sectionTitle}>
        {t('containmentprotocol.discardPile')} ({state.discard.length})
      </h3>
      <ul className={styles.discardGroups}>
        {groups.map(g => (
          <li
            key={g.color}
            className={styles.discardGroup}
            aria-label={t('containmentprotocol.discardGroup', {
              color: colorName(g.color),
              values: g.values.length ? g.values.join(', ') : t('containmentprotocol.none'),
            })}
          >
            <span className={styles.discardColor} data-color={g.color} aria-hidden='true'>
              {colorName(g.color)}
            </span>
            <span className={styles.discardValues} aria-hidden='true'>
              {g.values.map((v, i) => (
                // biome-ignore lint/suspicious/noArrayIndexKey: equal values repeat in a group
                <ModuleCard key={i} color={g.color} value={v} size='sm' label='' />
              ))}
            </span>
          </li>
        ))}
      </ul>
    </section>
  )
}

function Debrief({ t, state }: { t: TFunction; state: ContainmentProtocolState }) {
  const outcome = state.outcome || 'completed'
  return (
    <section
      className={styles.debrief}
      data-outcome={outcome}
      aria-labelledby='cp-debrief-title'
      {...testId('cp-debrief')}
    >
      <h2 id='cp-debrief-title' className={styles.debriefTitle}>
        {t(`containmentprotocol.outcome.${outcome}`)}
      </h2>
      <p className={styles.debriefScore}>
        {t('containmentprotocol.finalScore', { score: state.score, max: state.max_score })}
      </p>
      <p className={styles.debriefRating} {...testId('cp-rating')}>
        {t(teamRatingKey(state.score, state.max_score))}
      </p>
      {state.end_reason && (
        <p className={styles.debriefReason}>
          {t(`containmentprotocol.endReason.${state.end_reason}`)}
        </p>
      )}
    </section>
  )
}
