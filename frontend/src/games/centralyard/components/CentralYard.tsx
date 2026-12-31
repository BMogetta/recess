import type { TFunction } from 'i18next'
import { useEffect, useMemo, useState } from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { useGameTopBarSlot } from '@/features/game/top-bar-slot'
import { useGameSounds } from '@/lib/sfx'
import { Avatar, type AvatarSpec, avatarFromList } from '@/ui/avatar'
import {
  type CardEntry,
  CardHand,
  CardPile,
  CardTable,
  CardZone,
  HandSortMenu,
  type HandSortMode,
  OpponentHand,
  useHandOrder,
} from '@/ui/cards'
import { useHintsEnabled } from '@/ui/hints'
import { GameViewport } from '@/ui/layout'
import { SeatReaction } from '@/ui/reactions'
import { useGameHotkeys } from '@/ui/shortcuts'
import { testId } from '@/utils/testId'
import { CENTRAL_YARD_HOTKEYS } from '../shortcuts'
import { CardBack } from './CardBack'
import { CardFace, useCardName } from './CardFace'
import styles from './CentralYard.module.css'
import {
  EMPTY_SELECTION,
  evaluateSelection,
  handSize,
  intentPayload,
  marketGuardSlots,
  type Selection,
  sellableGoods,
} from './legality'
import { RoundSummary } from './RoundSummary'
import { centralYardSoundEvents, centralYardSounds } from './sounds'
import {
  BONUS_TIERS,
  type CardName,
  type CentralYardState,
  cardKey,
  GOODS,
  type GoodName,
  GUARD,
  noProgressTurnsLeft,
  YARD_CONTROL_POINTS,
} from './types'
import {
  DECK_ANCHOR,
  DISCARD_ANCHOR,
  favorsAnchor,
  handAnchor,
  MARKET_ANCHOR,
  useCardIds,
} from './useCardIds'

interface PlayerInfo {
  id: string
  username: string
  is_bot?: boolean
  bot_profile?: 'easy' | 'medium' | 'hard' | 'aggressive'
  /** From the room's player list; null when it carried none. */
  avatar?: AvatarSpec | null
}

interface Props {
  state: CentralYardState
  currentPlayerId: string
  localPlayerId: string
  /** May return a promise of whether the server accepted the move. */
  onMove: (payload: Record<string, unknown>) => Promise<boolean> | undefined
  disabled: boolean
  isOver: boolean
  players?: PlayerInfo[]
}

const renderBack = () => <CardBack />

const CY_SORT_MODES: readonly HandSortMode[] = ['drawn', 'type', 'value', 'manual']

/** Goods in the yard's order, then bribed guards. */
function cardOrder(card: CardName): number {
  const i = (GOODS as readonly string[]).indexOf(card)
  return i < 0 ? GOODS.length : i
}

/** Central Yard renderer. @package */
export function CentralYard({
  state,
  currentPlayerId,
  localPlayerId,
  onMove,
  disabled,
  isOver,
  players = [],
}: Props) {
  const { t } = useTranslation()
  const cardName = useCardName()
  const topBarSlot = useGameTopBarSlot()
  const ids = useCardIds(state, localPlayerId)
  useGameSounds(centralYardSounds, state, centralYardSoundEvents)

  const isSpectator = !state.players.includes(localPlayerId)
  const self = isSpectator ? state.players[1] : localPlayerId
  const opponent = state.players.find(p => p !== self) ?? state.players[0]
  const matchOver = isOver || state.phase === 'game_over'
  const isMyTurn = !isSpectator && !disabled && !matchOver && currentPlayerId === localPlayerId

  const [selection, setSelection] = useState<Selection>(EMPTY_SELECTION)
  const [pending, setPending] = useState(false)
  const [dismissedRound, setDismissedRound] = useState<number | null>(null)

  const getUsername = (id: string) => players.find(p => p.id === id)?.username ?? id.slice(0, 8)

  // A new server state (or losing the turn) invalidates the selection.
  const stateKey = `${state.round}:${state.market.join(',')}:${(state.hands[localPlayerId] ?? []).join(',')}:${currentPlayerId}`
  // biome-ignore lint/correctness/useExhaustiveDependencies: reset whenever the visible state changes
  useEffect(() => {
    setSelection(EMPTY_SELECTION)
    setPending(false)
  }, [stateKey])

  const evaluation = evaluateSelection(state, localPlayerId, selection)
  const guardSlots = marketGuardSlots(state)
  const myHandSize = handSize(state, localPlayerId)
  const myFavors = state.favors[localPlayerId] ?? 0

  // Hand entries carry their selection, so the selection survives id reuse.
  const [selectedHandIds, setSelectedHandIds] = useState<string[]>([])
  // biome-ignore lint/correctness/useExhaustiveDependencies: same reset as the selection
  useEffect(() => setSelectedHandIds([]), [stateKey])
  // Hints mark the hand cards that can be sold now.
  const hintsOn = useHintsEnabled() && isMyTurn && !pending
  const sellable = hintsOn ? sellableGoods(ids.hand.map(h => h.data)) : null
  const handEntries: CardEntry<CardName>[] = ids.hand.map(e => {
    const sel = selectedHandIds.includes(e.id)
    const hint = sellable?.has(e.data as GoodName) ?? false
    // The kit names a card button by its face text; the label only adds state.
    const label = [sel ? t('centralyard.selected') : '', hint ? t('game.hints.canSell') : '']
      .filter(Boolean)
      .join('. ')
    return { ...e, hint, label: label || undefined }
  })

  // By goods: the yard's goods order, guards last. By value: the good whose
  // next token is worth most first.
  const handOrder = useHandOrder(
    'centralyard',
    handEntries,
    {
      type: c => [cardOrder(c)],
      value: c => [-(state.goods_tokens[c]?.[0] ?? -1), cardOrder(c)],
    },
    CY_SORT_MODES,
  )

  function toggleHand(entry: CardEntry<CardName> | null) {
    if (!isMyTurn || pending) return
    if (!entry) {
      clear()
      return
    }
    const nextIds = selectedHandIds.includes(entry.id)
      ? selectedHandIds.filter(id => id !== entry.id)
      : [...selectedHandIds, entry.id]
    setSelectedHandIds(nextIds)
    setSelection(s => ({
      ...s,
      hand: ids.hand.filter(h => nextIds.includes(h.id)).map(h => h.data),
    }))
  }

  function toggleMarket(slot: number) {
    if (!isMyTurn || pending) return
    setSelection(s => {
      if (state.market[slot] === GUARD) {
        // Guards are always taken together (section 5.3).
        const allGuards = guardSlots.every(g => s.market.includes(g))
        return {
          ...s,
          market: allGuards
            ? s.market.filter(m => !guardSlots.includes(m))
            : [...s.market.filter(m => state.market[m] !== GUARD), ...guardSlots],
        }
      }
      return {
        ...s,
        market: s.market.includes(slot) ? s.market.filter(m => m !== slot) : [...s.market, slot],
      }
    })
  }

  function setGuards(n: number) {
    if (!isMyTurn || pending) return
    setSelection(s => ({ ...s, guards: Math.max(0, Math.min(myFavors, n)) }))
  }

  function clear() {
    setSelection(EMPTY_SELECTION)
    setSelectedHandIds([])
  }

  function submit(payload: Record<string, unknown>) {
    if (!isMyTurn || pending) return
    setPending(true)
    const result = onMove(payload)
    Promise.resolve(result).then(ok => {
      if (ok === false) setPending(false)
    })
  }

  const canSubmit = isMyTurn && !pending && evaluation.intent !== null && !evaluation.problem

  useGameHotkeys('centralyard', [
    {
      hotkey: CENTRAL_YARD_HOTKEYS['centralyard.confirm'],
      run: () => evaluation.intent && submit(intentPayload(evaluation.intent)),
      enabled: canSubmit,
    },
    {
      hotkey: CENTRAL_YARD_HOTKEYS['centralyard.guards'],
      run: () => submit({ action: 'take_guards' }),
      enabled: isMyTurn && !pending && guardSlots.length > 0,
    },
  ])

  // Round summary: shown once per finished round, at the start of the next
  // round (nothing played yet). The end of the match is the platform's match
  // summary, which shows the deciding round itself.
  const lastRound = state.last_round ?? null
  const freshRound =
    lastRound !== null && lastRound.round === state.round - 1 && (state.round_turns ?? 0) === 0
  const forfeit = state.forfeit || null
  const showSummary =
    !matchOver && lastRound !== null && dismissedRound !== lastRound.round && freshRound

  const marketEntries = useMemo(
    () =>
      ids.market.flatMap((e, slot) => (e ? [{ ...e, slot }] : [])) as (CardEntry<CardName> & {
        slot: number
      })[],
    [ids.market],
  )
  const slotOf = (id: string) => marketEntries.find(e => e.id === id)?.slot ?? -1

  const announce = describeLastAction(state, getUsername, cardName, t)
  const stallLeft = matchOver ? null : noProgressTurnsLeft(state)
  const yardLeader = favorsLeader(state)

  const topBarExtras = (
    <span className={styles.roundBadge}>
      {t('centralyard.roundBadge', { n: state.round })} · {t(`centralyard.mode.${state.mode}`)}
    </span>
  )

  return (
    <CardTable>
      {topBarSlot && createPortal(topBarExtras, topBarSlot)}
      <GameViewport
        tid='cy-board'
        className={styles.viewport}
        opponentsPlacement='side'
        sideLabel={t('centralyard.sidePanel')}
        opponents={
          <PlayerPanel
            state={state}
            playerId={opponent}
            username={getUsername(opponent)}
            info={players.find(p => p.id === opponent)}
            isTurn={currentPlayerId === opponent && !matchOver}
            favorsEntries={ids.favors[opponent] ?? []}
            position='top'
          >
            <OpponentHand
              renderBack={renderBack}
              count={handSize(state, opponent)}
              anchorName={handAnchor(opponent)}
              label={t('centralyard.opponentHand', {
                name: getUsername(opponent),
                count: handSize(state, opponent),
              })}
            />
          </PlayerPanel>
        }
        board={
          <section className={styles.yard} aria-label={t('centralyard.yard')}>
            <div className={styles.piles}>
              <div className={styles.pileSlot} {...testId('cy-deck')}>
                <CardPile
                  count={state.deck_count}
                  faceDown={true}
                  anchorName={DECK_ANCHOR}
                  renderBack={renderBack}
                  label={t('centralyard.deckLabel', { count: state.deck_count })}
                  size='sm'
                />
                <span className={styles.slotLabel}>
                  {t('centralyard.deck')} · {state.deck_count}
                </span>
              </div>
              <div className={styles.pileSlot} {...testId('cy-discard')}>
                <CardZone
                  cards={ids.discard}
                  renderCard={c => <CardFace card={c} />}
                  layout='pile'
                  size='sm'
                  anchorName={DISCARD_ANCHOR}
                  label={t('centralyard.discardLabel', { count: state.discard.length })}
                  emptyLabel={t('centralyard.discardEmpty')}
                  showCount={true}
                />
                <span className={styles.slotLabel}>{t('centralyard.discard')}</span>
              </div>
            </div>

            <div className={styles.marketWrap}>
              <span className={styles.zoneTitle} id='cy-market-title'>
                {t('centralyard.market')}
              </span>
              <div {...testId('cy-market')}>
                <CardZone
                  cards={marketEntries.map(e => {
                    const sel = selection.market.includes(e.slot)
                    return { ...e, label: sel ? t('centralyard.selected') : undefined }
                  })}
                  renderCard={(c, entry) => (
                    <CardFace
                      card={c}
                      selected={selection.market.includes(slotOf(entry.id))}
                      tid={`cy-market-${slotOf(entry.id)}`}
                    />
                  )}
                  layout='row'
                  anchorName={MARKET_ANCHOR}
                  label={t('centralyard.marketLabel')}
                  onCardClick={isMyTurn && !pending ? e => toggleMarket(slotOf(e.id)) : undefined}
                />
              </div>
              {/* The live region stays mounted so screen readers announce the
                  warning when its text appears. */}
              <div role='status'>
                {stallLeft !== null && (
                  <p className={styles.stall} {...testId('cy-stall')}>
                    {t('centralyard.stall', { count: stallLeft })}
                  </p>
                )}
              </div>
            </div>
          </section>
        }
        side={
          <div className={styles.tokens}>
            <span className={styles.zoneTitle}>{t('centralyard.goodsTokens')}</span>
            <ul className={styles.stacks}>
              {GOODS.map(g => {
                const stack = state.goods_tokens[g] ?? []
                const key = cardKey(g)
                return (
                  <li
                    key={g}
                    className={styles.stack}
                    data-card={key}
                    data-empty={stack.length === 0 || undefined}
                    aria-label={t('centralyard.stackLabel', {
                      good: cardName(g),
                      count: stack.length,
                      top: stack[0] ?? 0,
                    })}
                    {...testId(`cy-stack-${key}`)}
                  >
                    <span className={styles.stackTop} aria-hidden='true'>
                      {stack.length > 0 ? stack[0] : '–'}
                    </span>
                    <span className={styles.stackName} aria-hidden='true'>
                      {cardName(g)}
                    </span>
                    <span className={styles.stackRest} aria-hidden='true'>
                      {stack.slice(1).join(' ')}
                    </span>
                  </li>
                )
              })}
            </ul>
            <div className={styles.bonusRow}>
              {BONUS_TIERS.map(tier => (
                <div
                  key={tier}
                  className={styles.bonusPile}
                  data-empty={(state.bonus_counts[tier] ?? 0) === 0 || undefined}
                  role='img'
                  aria-label={t('centralyard.bonusLabel', {
                    tier: t(`centralyard.tiers.${tier}`),
                    count: state.bonus_counts[tier] ?? 0,
                  })}
                  {...testId(`cy-bonus-${tier}`)}
                >
                  <span className={styles.bonusTier}>{t(`centralyard.tiersShort.${tier}`)}</span>
                  <span className={styles.bonusCount}>×{state.bonus_counts[tier] ?? 0}</span>
                </div>
              ))}
              <div
                className={styles.yardToken}
                role='img'
                aria-label={t('centralyard.yardControlLabel', {
                  points: YARD_CONTROL_POINTS,
                  leader: yardLeader ? getUsername(yardLeader) : t('centralyard.nobody'),
                })}
                {...testId('cy-yard-token')}
              >
                <span className={styles.yardPoints}>+{YARD_CONTROL_POINTS}</span>
                <span className={styles.yardName}>{t('centralyard.yardControl')}</span>
                <span className={styles.yardLeader}>
                  {yardLeader ? getUsername(yardLeader) : t('centralyard.nobody')}
                </span>
              </div>
            </div>
          </div>
        }
        actions={
          <div className={styles.actionsStack}>
            <div
              className={styles.srOnly}
              role='status'
              aria-live='polite'
              {...testId('cy-announce')}
            >
              {announce}
            </div>
            {!isSpectator && !matchOver && (
              <div className={styles.actionBar} {...testId('cy-actions')}>
                <p
                  className={styles.hint}
                  data-problem={
                    (evaluation.problem && evaluation.problem !== 'select') || undefined
                  }
                  aria-live='polite'
                  {...testId('cy-hint')}
                >
                  {isMyTurn
                    ? hintText(evaluation, t, cardName)
                    : t('centralyard.hint.waiting', { name: getUsername(currentPlayerId) })}
                </p>
                <div className={styles.buttons}>
                  {guardSlots.length > 0 && (
                    <button
                      type='button'
                      className='btn btn-ghost'
                      disabled={!isMyTurn || pending}
                      onClick={() => submit({ action: 'take_guards' })}
                      {...testId('cy-action-guards')}
                    >
                      {t('centralyard.action.takeGuards', { count: guardSlots.length })}
                    </button>
                  )}
                  <button
                    type='button'
                    className='btn btn-ghost'
                    disabled={!isMyTurn || pending || evaluation.problem === 'select'}
                    onClick={clear}
                    {...testId('cy-action-clear')}
                  >
                    {t('centralyard.action.clear')}
                  </button>
                  <button
                    type='button'
                    className='btn btn-primary'
                    disabled={!canSubmit}
                    onClick={() => evaluation.intent && submit(intentPayload(evaluation.intent))}
                    {...testId('cy-action-submit')}
                  >
                    {submitLabel(evaluation, t)}
                  </button>
                </div>
              </div>
            )}

            {forfeit && matchOver && (
              <p className={styles.forfeit} role='status' {...testId('cy-forfeit')}>
                {t('centralyard.forfeit', {
                  name: getUsername(forfeit),
                  winner: state.winner_id ? getUsername(state.winner_id) : '',
                })}
              </p>
            )}

            {showSummary && lastRound && (
              <RoundSummary
                result={lastRound}
                players={state.players}
                localPlayerId={localPlayerId}
                getUsername={getUsername}
                sealsToWin={state.seals_to_win}
                onDismiss={() => setDismissedRound(lastRound.round)}
              />
            )}
          </div>
        }
        hand={
          <PlayerPanel
            state={state}
            playerId={self}
            username={getUsername(self)}
            info={players.find(p => p.id === self)}
            isTurn={currentPlayerId === self && !matchOver}
            favorsEntries={ids.favors[self] ?? []}
            position='bottom'
            isLocal={!isSpectator}
            favorsControls={
              isMyTurn && myFavors > 0 ? (
                <div className={styles.stepper}>
                  <button
                    type='button'
                    className='btn btn-ghost btn-sm'
                    onClick={() => setGuards(selection.guards - 1)}
                    disabled={selection.guards === 0 || pending}
                    aria-label={t('centralyard.giveGuardLess')}
                    {...testId('cy-guard-minus')}
                  >
                    −
                  </button>
                  <span className={styles.stepperValue} aria-live='polite'>
                    {t('centralyard.giveGuards', { count: selection.guards })}
                  </span>
                  <button
                    type='button'
                    className='btn btn-ghost btn-sm'
                    onClick={() => setGuards(selection.guards + 1)}
                    disabled={selection.guards >= myFavors || pending}
                    aria-label={t('centralyard.giveGuardMore')}
                    {...testId('cy-guard-plus')}
                  >
                    +
                  </button>
                </div>
              ) : null
            }
          >
            {isSpectator ? (
              <OpponentHand
                renderBack={renderBack}
                count={handSize(state, self)}
                anchorName={handAnchor(self)}
                label={t('centralyard.opponentHand', {
                  name: getUsername(self),
                  count: handSize(state, self),
                })}
              />
            ) : (
              <div className={styles.handWrap}>
                <CardHand
                  cards={handOrder.cards}
                  renderCard={(c, entry) => (
                    <CardFace
                      card={c}
                      selected={selectedHandIds.includes(entry.id)}
                      tid={`cy-hand-${ids.hand.findIndex(h => h.id === entry.id)}`}
                    />
                  )}
                  label={t('centralyard.yourHand', { count: myHandSize })}
                  selectedIds={selectedHandIds}
                  onSelect={toggleHand}
                  inactive={!isMyTurn || pending}
                  anchorName={handAnchor(localPlayerId)}
                  renderCaption={e =>
                    selectedHandIds.includes(e.id) ? t('centralyard.selected') : null
                  }
                  emptyLabel={t('centralyard.handEmpty')}
                  onReorder={handOrder.reorder}
                  movedLabel={(position, count) => t('game.handSort.moved', { position, count })}
                  reorderHint={t('game.handSort.reorderNote')}
                  toolbar={
                    <HandSortMenu
                      mode={handOrder.mode}
                      modes={handOrder.modes}
                      onChange={handOrder.setMode}
                      labels={{ type: t('game.handSort.goods') }}
                    />
                  }
                />
              </div>
            )}
          </PlayerPanel>
        }
      />
    </CardTable>
  )
}

type TFn = TFunction

function submitLabel(ev: ReturnType<typeof evaluateSelection>, t: TFn): string {
  const intent = ev.intent
  if (!intent) return t('centralyard.action.choose')
  switch (intent.kind) {
    case 'take_good':
      return t('centralyard.action.take')
    case 'take_guards':
      return t('centralyard.action.takeGuardsShort')
    case 'exchange':
      return t('centralyard.action.exchange', { count: intent.takeSlots.length })
    case 'sell':
      return t('centralyard.action.sell', { count: intent.count })
  }
}

function hintText(
  ev: ReturnType<typeof evaluateSelection>,
  t: TFn,
  cardName: (c: string) => string,
): string {
  if (ev.problem) return t(`centralyard.hint.${ev.problem}`)
  const intent = ev.intent
  if (intent?.kind === 'sell' && ev.sell) {
    const points = ev.sell.tokens.reduce((a, b) => a + b, 0)
    const base = t('centralyard.hint.sellPreview', {
      count: intent.count,
      good: cardName(intent.good),
      points,
    })
    return ev.sell.bonusTier
      ? `${base} ${t('centralyard.hint.sellBonus', { tier: t(`centralyard.tiers.${ev.sell.bonusTier}`) })}`
      : base
  }
  return t('centralyard.hint.ready')
}

/** Seat with strictly more bribed guards, or null when tied. */
function favorsLeader(state: CentralYardState): string | null {
  const [a, b] = state.players
  const fa = state.favors[a] ?? 0
  const fb = state.favors[b] ?? 0
  if (fa === fb) return null
  return fa > fb ? a : b
}

function describeLastAction(
  state: CentralYardState,
  getUsername: (id: string) => string,
  cardName: (c: string) => string,
  t: TFn,
): string {
  const la = state.last_action
  if (!la) return ''
  const name = getUsername(la.player_id)
  switch (la.action) {
    case 'take_good':
      return t('centralyard.log.take', { name, card: cardName(la.taken?.[0] ?? '') })
    case 'take_guards':
      return t('centralyard.log.takeGuards', { name, count: la.taken?.length ?? 0 })
    case 'exchange':
      return t('centralyard.log.exchange', {
        name,
        taken: (la.taken ?? []).map(cardName).join(', '),
        given: (la.given ?? []).map(cardName).join(', '),
      })
    case 'sell':
      return t('centralyard.log.sell', {
        name,
        count: la.count ?? 0,
        good: cardName(la.good ?? ''),
        points: (la.tokens ?? []).reduce((a, b) => a + b, 0),
      })
    case 'timeout':
      return t('centralyard.log.timeout', { name })
  }
  return ''
}

// ---------------------------------------------------------------------------
// Player panel
// ---------------------------------------------------------------------------

interface PanelProps {
  state: CentralYardState
  playerId: string
  username: string
  info?: PlayerInfo
  isTurn: boolean
  favorsEntries: CardEntry<CardName>[]
  position: 'top' | 'bottom'
  isLocal?: boolean
  favorsControls?: React.ReactNode
  children: React.ReactNode
}

function PlayerPanel({
  state,
  playerId,
  username,
  info,
  isTurn,
  favorsEntries,
  position,
  isLocal = false,
  favorsControls,
  children,
}: PanelProps) {
  const { t } = useTranslation()
  const cardName = useCardName()
  const earned = state.earned[playerId] ?? { goods: [], bonus: [] }
  const goodsPoints = earned.goods.reduce((a, g) => a + g.value, 0)
  const seals = state.seals[playerId] ?? 0
  const known = isLocal ? [] : (state.known_cards[playerId] ?? [])

  return (
    <section
      className={styles.panel}
      data-position={position}
      data-turn={isTurn || undefined}
      aria-label={t('centralyard.playerArea', { name: username })}
      {...testId(isLocal ? 'cy-local-panel' : `cy-panel-${position}`)}
    >
      <header className={styles.panelHeader}>
        <span className={styles.turnDot} aria-hidden='true' />
        <SeatReaction playerId={playerId}>
          <Avatar playerId={playerId} spec={avatarFromList(info)} size='sm' />
        </SeatReaction>
        <span className={styles.playerName}>{username}</span>
        {info?.is_bot && (
          <span className={styles.botBadge}>
            {t('centralyard.bot', { profile: info.bot_profile ?? '' })}
          </span>
        )}
        {isTurn && <span className={styles.turnText}>{t('centralyard.turn')}</span>}
        <span
          className={styles.seals}
          role='img'
          aria-label={t('centralyard.sealsLabel', { count: seals, total: state.seals_to_win })}
          {...testId(`cy-seals-${playerId}`)}
        >
          {Array.from({ length: state.seals_to_win }, (_, i) => (
            <span
              // biome-ignore lint/suspicious/noArrayIndexKey: seals are positional slots
              key={i}
              className={styles.seal}
              data-won={i < seals || undefined}
            />
          ))}
        </span>
      </header>

      <div className={styles.panelBody}>
        <div className={styles.handArea}>{children}</div>

        <div className={styles.favors} {...testId(`cy-favors-${playerId}`)}>
          <CardZone
            cards={favorsEntries}
            renderCard={c => <CardFace card={c} />}
            layout='pile'
            size='sm'
            anchorName={favorsAnchor(playerId)}
            label={t('centralyard.favorsLabel', {
              name: username,
              count: state.favors[playerId] ?? 0,
            })}
            emptyLabel={t('centralyard.favorsEmpty')}
            showCount={true}
          />
          <span className={styles.slotLabel}>
            {t('centralyard.favors')} · {state.favors[playerId] ?? 0}
          </span>
          {favorsControls}
        </div>

        <div className={styles.earned} {...testId(`cy-earned-${playerId}`)}>
          <span className={styles.slotLabel}>{t('centralyard.earned')}</span>
          <ul
            className={styles.tokenList}
            aria-label={t('centralyard.goodsEarned', { points: goodsPoints })}
          >
            {earned.goods.map((g, i) => (
              <li
                // biome-ignore lint/suspicious/noArrayIndexKey: earned tokens are append-only
                key={i}
                className={styles.token}
                data-card={cardKey(g.good)}
                title={cardName(g.good)}
              >
                {g.value}
              </li>
            ))}
            {earned.bonus.map((b, i) => (
              <li
                // biome-ignore lint/suspicious/noArrayIndexKey: earned tokens are append-only
                key={`b${i}`}
                className={styles.bonusToken}
                aria-label={t('centralyard.bonusEarned', {
                  tier: t(`centralyard.tiers.${b.tier}`),
                  value: b.value ?? '?',
                })}
              >
                {b.value ?? '?'}
              </li>
            ))}
          </ul>
          <span className={styles.earnedTotal}>
            {t('centralyard.visiblePoints', { points: goodsPoints, bonus: earned.bonus.length })}
          </span>
          {known.length > 0 && (
            <span className={styles.known} {...testId(`cy-known-${playerId}`)}>
              {t('centralyard.known', { cards: known.map(cardName).join(', ') })}
            </span>
          )}
        </div>
      </div>
    </section>
  )
}
