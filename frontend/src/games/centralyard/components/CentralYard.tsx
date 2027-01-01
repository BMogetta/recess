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
import { GameTable, useFloatingHeight } from '@/ui/layout'
import { SeatReaction } from '@/ui/reactions'
import { useGameHotkeys } from '@/ui/shortcuts'
import { BoardStage } from '@/ui/stage'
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
import { YARD_CONCRETE } from './tableMaterial'
import {
  BONUS_TIERS,
  type CardName,
  type CentralYardState,
  cardKey,
  GOODS,
  type GoodName,
  GUARD,
  isGood,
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
import {
  BonusPile,
  EarnedTokens,
  GoodsStackPile,
  PileTag,
  SealTrack,
  YardControlToken,
} from './YardToken'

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
  const isOwnTurn = !isSpectator && !matchOver && currentPlayerId === localPlayerId
  // The page disables the renderer while a move is in flight, so it is still
  // the own turn even when the player cannot act.
  const isMyTurn = isOwnTurn && !disabled

  const [selection, setSelection] = useState<Selection>(EMPTY_SELECTION)
  const [pending, setPending] = useState(false)
  const [dismissedRound, setDismissedRound] = useState<number | null>(null)
  const [statusRef, statusHeight] = useFloatingHeight<HTMLDivElement>()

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
      run: () => submit(intentPayload({ kind: 'take_guards' })),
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

  const piles = (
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
        <PileTag className={styles.pileTag} name={t('centralyard.deck')} count={state.deck_count} />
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
        <PileTag className={styles.pileTag} name={t('centralyard.discard')} />
      </div>
    </div>
  )

  const goodsTokens = (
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
              data-empty={stack.length === 0 || undefined}
              aria-label={
                stack.length > 0
                  ? t('centralyard.stackLabel', {
                      good: cardName(g),
                      count: stack.length,
                      top: stack[0],
                    })
                  : t('centralyard.stackEmptyLabel', { good: cardName(g) })
              }
              {...testId(`cy-stack-${key}`)}
            >
              <span className={styles.stackPile} aria-hidden='true'>
                <GoodsStackPile good={g} values={stack} />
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
            <BonusPile count={state.bonus_counts[tier] ?? 0} />
            <span className={styles.bonusTier}>{t(`centralyard.tiersShort.${tier}`)}</span>
            <span className={styles.bonusCount}>×{state.bonus_counts[tier] ?? 0}</span>
          </div>
        ))}
        <div
          className={styles.yardToken}
          data-leading={yardLeader !== null || undefined}
          role='img'
          aria-label={t('centralyard.yardControlLabel', {
            points: YARD_CONTROL_POINTS,
            leader: yardLeader ? getUsername(yardLeader) : t('centralyard.nobody'),
          })}
          {...testId('cy-yard-token')}
        >
          <YardControlToken points={YARD_CONTROL_POINTS} leader={yardLeader} />
          <span className={styles.yardName}>{t('centralyard.yardControl')}</span>
          <span className={styles.yardLeader}>
            {yardLeader ? getUsername(yardLeader) : t('centralyard.nobody')}
          </span>
        </div>
      </div>
    </div>
  )

  const status = (
    <div
      ref={statusRef}
      className={styles.status}
      data-turn={isOwnTurn || undefined}
      data-over={matchOver || undefined}
      {...testId('cy-status')}
    >
      <p className={styles.announce} role='status' aria-live='polite' {...testId('cy-announce')}>
        {announce}
      </p>
      {/* The live region stays mounted so screen readers announce the
          warning when its text appears. */}
      <div role='status' className={styles.stallRegion}>
        {stallLeft !== null && (
          <p className={styles.stall} {...testId('cy-stall')}>
            {t('centralyard.stall', { count: stallLeft })}
          </p>
        )}
      </div>
      {forfeit && matchOver && (
        <p className={styles.forfeit} role='status' {...testId('cy-forfeit')}>
          {t('centralyard.forfeit', {
            name: getUsername(forfeit),
            winner: state.winner_id ? getUsername(state.winner_id) : '',
          })}
        </p>
      )}
      {!isSpectator && !matchOver && (
        <div className={styles.actionBar} {...testId('cy-actions')}>
          <p
            className={styles.hint}
            data-problem={(evaluation.problem && evaluation.problem !== 'select') || undefined}
            aria-live='polite'
            {...testId('cy-hint')}
          >
            {!isOwnTurn
              ? t('centralyard.hint.waiting', { name: getUsername(currentPlayerId) })
              : pending || !isMyTurn
                ? t('centralyard.hint.sending')
                : hintText(evaluation, t, cardName)}
          </p>
          {isMyTurn && myFavors > 0 && (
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
          )}
          <div className={styles.buttons}>
            {guardSlots.length > 0 && (
              <button
                type='button'
                className='btn btn-ghost btn-sm'
                disabled={!isMyTurn || pending}
                onClick={() => submit(intentPayload({ kind: 'take_guards' }))}
                {...testId('cy-action-guards')}
              >
                {t('centralyard.action.takeGuards', { count: guardSlots.length })}
              </button>
            )}
            <button
              type='button'
              className='btn btn-ghost btn-sm'
              disabled={!isMyTurn || pending || evaluation.problem === 'select'}
              onClick={clear}
              {...testId('cy-action-clear')}
            >
              {t('centralyard.action.clear')}
            </button>
            <button
              type='button'
              className='btn btn-primary btn-sm'
              disabled={!canSubmit}
              onClick={() => evaluation.intent && submit(intentPayload(evaluation.intent))}
              {...testId('cy-action-submit')}
            >
              {submitLabel(evaluation, t)}
            </button>
          </div>
        </div>
      )}
    </div>
  )

  return (
    <CardTable>
      {topBarSlot && createPortal(topBarExtras, topBarSlot)}
      <GameTable
        tid='cy-board'
        material={YARD_CONCRETE}
        top={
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
          <BoardStage
            label={t('centralyard.yard')}
            maxFitScale={1.5}
            maxZoom={3}
            insets={{ bottom: statusHeight }}
            tid='cy-stage'
          >
            <div className={styles.yard}>
              <div className={styles.marketWrap}>
                <span className={styles.zoneTitle}>{t('centralyard.market')}</span>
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
              </div>
              {goodsTokens}
            </div>
          </BoardStage>
        }
        objects={piles}
        bottom={
          <PlayerPanel
            state={state}
            playerId={self}
            username={getUsername(self)}
            info={players.find(p => p.id === self)}
            isTurn={currentPlayerId === self && !matchOver}
            favorsEntries={ids.favors[self] ?? []}
            position='bottom'
            isLocal={!isSpectator}
            status={status}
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
            )}
          </PlayerPanel>
        }
      />
      {/* A dialog: it portals out of the table's size container. */}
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
// Seats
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
  /** Status bar, shown over the plate of the bottom seat. */
  status?: React.ReactNode
  children: React.ReactNode
}

/**
 * A seat at the table: the plate (name, seals, earned tokens) off the felt,
 * the hand straddling the rail and the bribed guards beside it.
 */
function PlayerPanel({
  state,
  playerId,
  username,
  info,
  isTurn,
  favorsEntries,
  position,
  isLocal = false,
  status,
  children,
}: PanelProps) {
  const { t } = useTranslation()
  const cardName = useCardName()
  const earned = state.earned[playerId] ?? { goods: [], bonus: [] }
  const goodsPoints = earned.goods.reduce((a, g) => a + g.value, 0)
  const seals = state.seals[playerId] ?? 0
  const known = isLocal ? [] : (state.known_cards[playerId] ?? [])
  const earnedGoods = earned.goods.flatMap(g =>
    isGood(g.good) ? [{ good: g.good, value: g.value, name: cardName(g.good) }] : [],
  )
  const goodsList = earnedGoods.map(g => `${g.name} ${g.value}`).join(', ')
  const earnedLabel = [
    earnedGoods.length > 0
      ? `${t('centralyard.goodsEarned', { points: goodsPoints })} (${goodsList})`
      : null,
    ...earned.bonus.map(b =>
      t('centralyard.bonusEarned', {
        tier: t(`centralyard.tiers.${b.tier}`),
        value: b.value ?? '?',
      }),
    ),
  ]
    .filter(Boolean)
    .join('. ')

  const plate = (
    <header className={styles.plate}>
      <span className={styles.plateName}>
        <span className={styles.turnDot} aria-hidden='true' />
        <SeatReaction playerId={playerId}>
          <Avatar playerId={playerId} spec={avatarFromList(info)} size='sm' />
        </SeatReaction>
        <span className={styles.playerName}>{username}</span>
        {isTurn && <span className={styles.turnChip}>{t('centralyard.turn')}</span>}
        <span className={styles.seals}>
          <SealTrack
            count={seals}
            total={state.seals_to_win}
            label={t('centralyard.sealsLabel', { count: seals, total: state.seals_to_win })}
            tid={`cy-seals-${playerId}`}
          />
        </span>
      </span>
      <div className={styles.earned} {...testId(`cy-earned-${playerId}`)}>
        {info?.is_bot && (
          <span className={styles.chip}>
            {t('centralyard.bot', { profile: info.bot_profile ?? '' })}
          </span>
        )}
        <EarnedTokens
          goods={earnedGoods}
          bonus={earned.bonus.map(b => String(b.value ?? '?'))}
          label={earnedLabel}
        />
        <span className={styles.chip}>
          {t('centralyard.visiblePoints', { points: goodsPoints, bonus: earned.bonus.length })}
        </span>
        {known.length > 0 && (
          <span className={styles.chip} {...testId(`cy-known-${playerId}`)}>
            {t('centralyard.known', { cards: known.map(cardName).join(', ') })}
          </span>
        )}
      </div>
    </header>
  )

  const favors = (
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
      <PileTag
        className={styles.pileTag}
        name={t('centralyard.favors')}
        count={state.favors[playerId] ?? 0}
      />
    </div>
  )

  return (
    <section
      className={styles.seat}
      data-position={position}
      data-turn={isTurn || undefined}
      aria-label={t('centralyard.playerArea', { name: username })}
      {...testId(isLocal ? 'cy-local-panel' : `cy-panel-${position}`)}
    >
      {position === 'bottom' ? (
        <>
          <div className={styles.seatInfo}>
            {status}
            {plate}
          </div>
          <div className={styles.handArea}>{children}</div>
          <div className={styles.seatSide}>{favors}</div>
        </>
      ) : (
        <>
          {plate}
          <div className={styles.oppHand}>{children}</div>
          {favors}
        </>
      )}
    </section>
  )
}
