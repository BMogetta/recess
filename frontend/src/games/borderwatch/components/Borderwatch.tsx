import type { TFunction } from 'i18next'
import { type ReactNode, useEffect, useId, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { useGameTopBarSlot } from '@/features/game/top-bar-slot'
import { useMotionScale, useReducedMotionPreference } from '@/hooks/useMotionPreference'
import { useGameSounds } from '@/lib/sfx'
import { Avatar, type AvatarSpec, avatarFromList } from '@/ui/avatar'
import {
  type CardEntry,
  CardHand,
  CardPile,
  CardTable,
  CardZone,
  HandSortMenu,
  OpponentHand,
  useHandOrder,
} from '@/ui/cards'
import { useHintsEnabled } from '@/ui/hints'
import { Icon } from '@/ui/icons'
import { isModalOpen } from '@/ui/isModalOpen'
import { GameTable } from '@/ui/layout'
import { SeatReaction } from '@/ui/reactions'
import { useGameHotkeys } from '@/ui/shortcuts'
import { BoardStage } from '@/ui/stage'
import { testId } from '@/utils/testId'
import { BORDERWATCH_HOTKEYS } from '../shortcuts'
import { Board, type BoardInteraction } from './Board'
import styles from './Borderwatch.module.css'
import { CardBack } from './CardBack'
import { CardFace, useCardName } from './CardFace'
import { CAPTURE_SECONDS, captureStates, useCaptures } from './captures'
import { BW_SORT_KEYS, BW_SORT_MODES } from './handSort'
import {
  ambushPayload,
  canClaim,
  claimPayload,
  defectorPayload,
  drawPayload,
  hasLegalPlay,
  moveDestinations,
  opponentOf,
  passPayload,
  placementPosts,
  placePayload,
  playBlock,
  redeployPayload,
  scoutPayload,
  scoutReturnCount,
  scoutReturnPayload,
  targetsFor,
  terrainPosts,
} from './legality'
import { borderwatchSoundEvents, borderwatchSounds } from './sounds'
import {
  type BorderwatchState,
  type CardKind,
  cardKind,
  type DeckName,
  deckOf,
  type LastAction,
} from './types'
import {
  DISCARD_ANCHOR,
  handAnchor,
  ORDER_DECK_ANCHOR,
  TROOP_DECK_ANCHOR,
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
  state: BorderwatchState
  currentPlayerId: string
  localPlayerId: string
  /** May return a promise of whether the server accepted the move. */
  onMove: (payload: Record<string, unknown>) => Promise<boolean> | undefined
  disabled: boolean
  isOver: boolean
  players?: PlayerInfo[]
}

/**
 * Local targeting flow for the selected hand card: pick the card, then its
 * first target (a post, a marker or a board card), then for Redeploy and
 * Defector a destination post.
 */
type Flow =
  | { step: 'idle' }
  | { step: 'card'; handId: string; card: string }
  | { step: 'dest'; handId: string; card: string; post: number; target: string }

const renderTroopBack = () => <CardBack deck='troop' />
const renderOrderBack = () => <CardBack deck='order' />
const IDLE: Flow = { step: 'idle' }

/** Space kept between the floating status bar and the board at fit. */
const STATUS_GAP = 8

/**
 * Height of the status bar while it floats over the board (compact tables),
 * which the board stage keeps clear at fit; 0 while it sits in the seat.
 */
function useFloatingHeight<T extends HTMLElement>() {
  const ref = useRef<T | null>(null)
  const [height, setHeight] = useState(0)
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const measure = () =>
      setHeight(getComputedStyle(el).position === 'absolute' ? el.offsetHeight + STATUS_GAP : 0)
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  return [ref, height] as const
}

/** Borderwatch renderer. @package */
export function Borderwatch({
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
  const hintsOn = useHintsEnabled()
  useGameSounds(borderwatchSounds, state, borderwatchSoundEvents)

  const isSpectator = !state.players.includes(localPlayerId)
  const self = isSpectator ? (state.players[1] ?? state.players[0]) : localPlayerId
  const opponent = opponentOf(state, self)
  const matchOver = isOver || state.phase === 'game_over'
  const isMyTurn = !isSpectator && !disabled && !matchOver && currentPlayerId === localPlayerId

  const [flow, setFlow] = useState<Flow>(IDLE)
  const [returnIds, setReturnIds] = useState<string[]>([])
  const [pending, setPending] = useState(false)

  const [statusRef, statusHeight] = useFloatingHeight<HTMLDivElement>()

  const getUsername = (id: string) => players.find(p => p.id === id)?.username ?? id.slice(0, 8)

  // A new server state (or losing the turn) invalidates any selection.
  const stateKey = `${state.seq ?? ''}:${state.turn}:${state.phase}:${(state.hands[localPlayerId] ?? []).join(',')}:${state.discard.length}:${currentPlayerId}:${JSON.stringify(state.posts.map(p => [p.owner, p.capacity, Object.values(p.sides).map(s => s.cards.length)]))}`
  // biome-ignore lint/correctness/useExhaustiveDependencies: reset whenever the visible state changes
  useEffect(() => {
    setFlow(IDLE)
    setReturnIds([])
    setPending(false)
  }, [stateKey])

  const canPlay = isMyTurn && !pending && state.phase === 'claim'
  const drawing = isMyTurn && (state.phase === 'draw' || state.phase === 'scout_draw')
  const returning = isMyTurn && state.phase === 'scout_return'
  const mustPass = canPlay && !hasLegalPlay(state, localPlayerId)
  const returnCount = scoutReturnCount(state, localPlayerId)

  function cancel() {
    setFlow(IDLE)
    setReturnIds([])
  }

  // Escape cancels a targeting flow from anywhere, not only from the hand.
  useEffect(() => {
    if (flow.step === 'idle' && returnIds.length === 0) return
    const onKey = (e: KeyboardEvent) => {
      // A dialog over the game (shortcuts, rules) takes this Escape to close.
      if (e.key !== 'Escape' || e.defaultPrevented || isModalOpen()) return
      setFlow(IDLE)
      setReturnIds([])
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [flow.step, returnIds.length])

  function submit(payload: Record<string, unknown>) {
    if (!isMyTurn || pending) return
    setPending(true)
    const result = onMove(payload)
    Promise.resolve(result).then(ok => {
      if (ok === false) setPending(false)
    })
  }

  // ---- Hand ---------------------------------------------------------------

  const handEntries: CardEntry<string>[] = ids.hand.map(e => {
    const block = canPlay ? playBlock(state, localPlayerId, e.data) : null
    // Hints mark every card that can be played now.
    const hint = hintsOn && canPlay && block === null
    return {
      ...e,
      disabled: block !== null,
      hint,
      label: block
        ? t(`borderwatch.blocked.${block}`)
        : hint
          ? t('game.hints.legalPlay')
          : undefined,
    }
  })

  // Sorting by kind only matters with order cards in the game.
  const handOrder = useHandOrder(
    'borderwatch',
    handEntries,
    BW_SORT_KEYS,
    state.mode === 'orders' ? BW_SORT_MODES : BW_SORT_MODES.filter(m => m !== 'type'),
  )

  function onHandSelect(entry: CardEntry<string> | null) {
    if (returning) {
      if (!entry) return setReturnIds([])
      setReturnIds(sel =>
        sel.includes(entry.id)
          ? sel.filter(id => id !== entry.id)
          : sel.length >= returnCount
            ? sel
            : [...sel, entry.id],
      )
      return
    }
    if (!canPlay) return
    if (!entry || (flow.step !== 'idle' && flow.handId === entry.id)) {
      setFlow(IDLE)
      return
    }
    setFlow({ step: 'card', handId: entry.id, card: entry.data })
  }

  const selectedHandId = flow.step === 'idle' ? null : flow.handId
  const selectedKind: CardKind | null = flow.step === 'idle' ? null : cardKind(flow.card)

  function caption(entry: CardEntry<string>): string | null {
    if (returning) {
      const i = returnIds.indexOf(entry.id)
      if (i === 0) return t('borderwatch.scout.top')
      if (i === 1) return t('borderwatch.scout.second')
      return null
    }
    if (canPlay && entry.disabled) {
      const block = playBlock(state, localPlayerId, entry.data)
      return block ? t(`borderwatch.blockedShort.${block}`) : null
    }
    return null
  }

  // ---- Board interaction ----------------------------------------------------

  const interaction: BoardInteraction = { hints: hintsOn }
  if (canPlay && flow.step === 'idle') {
    interaction.claim = post =>
      canClaim(state, localPlayerId, post)
        ? {
            label: t('borderwatch.action.claimPost', { n: post + 1 }),
            onClick: () => submit(claimPayload(post)),
          }
        : null
  }
  if (canPlay && flow.step === 'card') {
    const { card } = flow
    const name = cardName(card)
    if (selectedKind === 'troop' || selectedKind === 'wild') {
      const open = placementPosts(state, localPlayerId)
      interaction.sideTarget = post =>
        open.includes(post)
          ? {
              label: t('borderwatch.target.place', { card: name, n: post + 1 }),
              onClick: () => submit(placePayload(card, post)),
            }
          : null
    } else if (selectedKind === 'terrain') {
      const posts = terrainPosts(state)
      interaction.markerTarget = post =>
        posts.includes(post)
          ? {
              label: t('borderwatch.target.terrain', { card: name, n: post + 1 }),
              onClick: () => submit(placePayload(card, post)),
            }
          : null
    } else if (
      selectedKind === 'redeploy' ||
      selectedKind === 'ambush' ||
      selectedKind === 'defector'
    ) {
      const kind = selectedKind
      const targets = targetsFor(state, localPlayerId, kind)
      const owner = kind === 'redeploy' ? 'self' : 'opp'
      interaction.cardTarget = (post, side, target) => {
        if (side !== owner || !targets.some(x => x.post === post && x.card === target)) return null
        const label = t(`borderwatch.target.${kind}`, { card: cardName(target), n: post + 1 })
        return {
          label,
          onClick: () => {
            if (kind === 'ambush') submit(ambushPayload(post, target))
            else setFlow({ step: 'dest', handId: flow.handId, card, post, target })
          },
        }
      }
    }
  }
  if (canPlay && flow.step === 'dest') {
    const { card, post: from, target } = flow
    const dests = moveDestinations(state, localPlayerId, from)
    interaction.picked = {
      post: from,
      owner: card === 'ORD_REDEPLOY' ? 'self' : 'opp',
      card: target,
    }
    interaction.sideTarget = post =>
      dests.includes(post)
        ? {
            label: t('borderwatch.target.moveTo', { card: cardName(target), n: post + 1 }),
            onClick: () =>
              submit(
                card === 'ORD_REDEPLOY'
                  ? redeployPayload(from, target, post)
                  : defectorPayload(from, target, post),
              ),
          }
        : null
  }

  // ---- Derived text ---------------------------------------------------------

  const hint = hintText({
    state,
    t,
    cardName,
    flow,
    isMyTurn,
    pending,
    mustPass,
    returnCount,
    returnSelected: returnIds.length,
    waitingFor: getUsername(currentPlayerId),
    canClaimAny: canPlay && state.posts.some((_, i) => canClaim(state, localPlayerId, i)),
  })
  const announce = describeLastAction(state.last_action ?? null, getUsername, cardName, t)

  // Securing a post plays its capture on the watchtower (visual only, never
  // waited on) and is announced in the last action line: a claim names its
  // post already, other posts secured in the same update are added.
  const reducedMotion = useReducedMotionPreference()
  const motionScale = useMotionScale()
  const captureFeed = useCaptures(state.posts, {
    lastClaim: state.last_action?.action === 'claim' ? state.last_action.post : undefined,
    animate: !reducedMotion && motionScale > 0,
    durationMs: CAPTURE_SECONDS * 1000 * motionScale,
  })
  const captureText = captureFeed.announce
    .map(c =>
      c.owner === localPlayerId
        ? t('borderwatch.capture.byYou', { n: c.post + 1 })
        : t('borderwatch.capture.by', { n: c.post + 1, name: getUsername(c.owner) }),
    )
    .join(' ')

  const myOrders = state.orders_played[self] ?? 0
  const oppOrders = state.orders_played[opponent] ?? 0
  const ordersMode = state.mode === 'orders'
  const returnCards = returnIds
    .map(id => ids.hand.find(h => h.id === id)?.data)
    .filter((c): c is string => Boolean(c))

  const knownTop = isSpectator ? null : (state.known_top[localPlayerId] ?? null)
  const knownText = knownTop
    ? [
        ...(knownTop.troop[0] ? [cardName(knownTop.troop[0])] : []),
        ...(knownTop.order[0] ? [cardName(knownTop.order[0])] : []),
      ]
    : []

  const topBarExtras = (
    <span className={styles.badge}>
      {t('borderwatch.turnBadge', { n: state.turn })} · {t(`borderwatch.mode.${state.mode}`)}
    </span>
  )

  // Hidden hands grow from the deck the last draw came from, so an
  // opponent's draw flies face-down from that pile into their fan.
  const drawSource = (player: string) => {
    const la = state.last_action
    const drew = la?.player_id === player && (la.action === 'draw' || la.action === 'scout_draw')
    return drew && la?.deck === 'order' ? ORDER_DECK_ANCHOR : TROOP_DECK_ANCHOR
  }

  const deckDraw = (deck: DeckName) =>
    drawing && !pending && (deck === 'troop' ? state.troop_count : state.order_count) > 0
      ? () => submit(drawPayload(deck, state.phase === 'scout_draw'))
      : undefined

  // ---- Keyboard shortcuts (BORDERWATCH_HOTKEYS) ----------------------------

  const claimPost =
    canPlay && flow.step === 'idle'
      ? state.posts.findIndex((_, i) => canClaim(state, localPlayerId, i))
      : -1
  // Confirm does what the primary button of the current step does.
  let confirm: (() => void) | null = null
  if (returning && returnCards.length === returnCount && !pending) {
    confirm = () => submit(scoutReturnPayload(returnCards))
  } else if (canPlay && flow.step === 'card' && selectedKind === 'scout') {
    confirm = () => submit(scoutPayload())
  }
  const drawTroop = deckDraw('troop')
  const drawOrder = ordersMode ? deckDraw('order') : undefined
  useGameHotkeys('borderwatch', [
    {
      hotkey: BORDERWATCH_HOTKEYS['borderwatch.confirm'],
      run: () => confirm?.(),
      enabled: confirm !== null,
    },
    {
      hotkey: BORDERWATCH_HOTKEYS['borderwatch.claim'],
      run: () => submit(claimPayload(claimPost)),
      enabled: claimPost >= 0,
    },
    {
      hotkey: BORDERWATCH_HOTKEYS['borderwatch.pass'],
      run: () => submit(passPayload()),
      enabled: mustPass,
    },
    {
      hotkey: BORDERWATCH_HOTKEYS['borderwatch.drawTroop'],
      run: () => drawTroop?.(),
      enabled: drawTroop !== undefined,
    },
    {
      hotkey: BORDERWATCH_HOTKEYS['borderwatch.drawOrder'],
      run: () => drawOrder?.(),
      enabled: drawOrder !== undefined,
    },
  ])

  const supply = (
    // biome-ignore lint/a11y/useSemanticElements: a fieldset would add form chrome to the piles
    <div className={styles.supply} aria-label={t('borderwatch.supply')} role='group'>
      <div className={styles.pileSlot} {...testId('bw-deck-troop')}>
        <CardPile
          count={state.troop_count}
          faceDown={true}
          anchorName={TROOP_DECK_ANCHOR}
          renderBack={renderTroopBack}
          label={t('borderwatch.deckLabel.troop', { count: state.troop_count })}
          size='sm'
          onDraw={deckDraw('troop')}
        />
        <span className={styles.slotLabel}>
          {t('borderwatch.deckName.troop')} · {state.troop_count}
        </span>
      </div>
      {ordersMode && (
        <div className={styles.pileSlot} {...testId('bw-deck-order')}>
          <CardPile
            count={state.order_count}
            faceDown={true}
            anchorName={ORDER_DECK_ANCHOR}
            renderBack={renderOrderBack}
            label={t('borderwatch.deckLabel.order', { count: state.order_count })}
            size='sm'
            onDraw={deckDraw('order')}
          />
          <span className={styles.slotLabel}>
            {t('borderwatch.deckName.order')} · {state.order_count}
          </span>
        </div>
      )}
      <div className={styles.pileSlot} {...testId('bw-discard')}>
        <CardZone
          cards={ids.discard}
          renderCard={c => <CardFace card={c} />}
          layout='pile'
          size='sm'
          anchorName={DISCARD_ANCHOR}
          label={t('borderwatch.discardLabel', {
            count: state.discard.length,
            top: state.discard.length
              ? cardName(state.discard[state.discard.length - 1])
              : t('borderwatch.discardEmpty'),
          })}
          emptyLabel={t('borderwatch.discardEmpty')}
          showCount={true}
        />
        <span className={styles.slotLabel}>{t('borderwatch.discard')}</span>
      </div>
    </div>
  )

  const orderLimitBlocked = myOrders > oppOrders
  const notes = (
    <>
      {ordersMode && !isSpectator && !matchOver && (
        <p
          className={styles.orderHint}
          data-blocked={orderLimitBlocked || undefined}
          {...testId('bw-order-limit')}
        >
          {orderLimitBlocked
            ? t('borderwatch.orderLimit.blocked', { name: getUsername(opponent) })
            : t('borderwatch.orderLimit.open')}
        </p>
      )}
      {knownText.length > 0 && (
        <p className={styles.meta} {...testId('bw-known-top')}>
          {t('borderwatch.knownTop', { cards: knownText.join(', ') })}
        </p>
      )}
      <p className={styles.legend}>{t('borderwatch.formationLegend')}</p>
    </>
  )

  const buttons = (
    <div className={styles.buttons}>
      {(flow.step !== 'idle' || returnIds.length > 0) && (
        <button
          type='button'
          className='btn btn-ghost btn-sm'
          onClick={cancel}
          {...testId('bw-cancel')}
        >
          {t('borderwatch.action.cancel')}
        </button>
      )}
      {canPlay && flow.step === 'card' && selectedKind === 'scout' && (
        <button
          type='button'
          className='btn btn-primary btn-sm'
          onClick={() => submit(scoutPayload())}
          {...testId('bw-play-scout')}
        >
          {t('borderwatch.action.playScout')}
        </button>
      )}
      {canPlay && flow.step === 'dest' && flow.card === 'ORD_REDEPLOY' && (
        <button
          type='button'
          className='btn btn-primary btn-sm'
          onClick={() => submit(redeployPayload(flow.post, flow.target, -1))}
          {...testId('bw-redeploy-discard')}
        >
          {t('borderwatch.action.discardCard', { card: cardName(flow.target) })}
        </button>
      )}
      {mustPass && (
        <button
          type='button'
          className='btn btn-primary btn-sm'
          onClick={() => submit(passPayload())}
          {...testId('bw-pass')}
        >
          {t('borderwatch.action.pass')}
        </button>
      )}
      {drawing &&
        (['troop', 'order'] as const)
          .filter(d => d === 'troop' || ordersMode)
          .map(d => (
            <button
              key={d}
              type='button'
              className='btn btn-primary btn-sm'
              disabled={!deckDraw(d)}
              onClick={deckDraw(d)}
              {...testId(`bw-draw-${d}`)}
            >
              {t(`borderwatch.action.draw.${d}`, {
                count: d === 'troop' ? state.troop_count : state.order_count,
              })}
            </button>
          ))}
      {returning && returnCards.length === 2 && (
        <button
          type='button'
          className='btn btn-ghost btn-sm'
          onClick={() => setReturnIds(([a, b]) => [b, a])}
          {...testId('bw-scout-swap')}
        >
          {t('borderwatch.action.swap')}
        </button>
      )}
      {returning && (
        <button
          type='button'
          className='btn btn-primary btn-sm'
          disabled={returnCards.length !== returnCount || pending}
          onClick={() => submit(scoutReturnPayload(returnCards))}
          {...testId('bw-scout-return')}
        >
          {t('borderwatch.action.returnCards', { count: returnCount })}
        </button>
      )}
    </div>
  )

  const status = (
    <div
      ref={statusRef}
      className={styles.status}
      data-turn={isMyTurn || undefined}
      data-over={matchOver || undefined}
      {...testId('bw-status')}
    >
      <NotesToggle
        label={t('borderwatch.sidePanel')}
        flagged={orderLimitBlocked && ordersMode && !isSpectator && !matchOver}
      >
        {notes}
      </NotesToggle>
      <div className={styles.statusText}>
        {/* One live region for both, so neither is dropped when they change together. */}
        <p className={styles.announce} role='status' aria-live='polite' {...testId('bw-announce')}>
          {[announce, captureText].filter(Boolean).join(' ')}
        </p>
        {matchOver && (
          <p className={styles.gameOver} role='status' {...testId('bw-game-over')}>
            {gameOverText(state, getUsername, t)}
          </p>
        )}
        {!isSpectator && !matchOver && (
          <div className={styles.actionBar} {...testId('bw-actions')}>
            <p className={styles.hint} aria-live='polite' {...testId('bw-hint')}>
              {hint}
            </p>
            {returning && state.scout_drawn.length > 0 && (
              <p className={styles.returnOrder} {...testId('bw-scout-drawn')}>
                {t('borderwatch.scout.drawnList', {
                  cards: state.scout_drawn.map(cardName).join(', '),
                })}
              </p>
            )}
            {returning && (
              <p className={styles.returnOrder} {...testId('bw-scout-order')}>
                {returnCards.length === 0
                  ? t('borderwatch.scout.none')
                  : returnCards
                      .map((c, i) =>
                        t(i === 0 ? 'borderwatch.scout.topItem' : 'borderwatch.scout.secondItem', {
                          card: cardName(c),
                          deck: t(`borderwatch.deckName.${deckOf(c)}`),
                        }),
                      )
                      .join(' · ')}
              </p>
            )}
          </div>
        )}
      </div>
      {!isSpectator && !matchOver && buttons}
    </div>
  )

  return (
    <CardTable>
      {topBarSlot && createPortal(topBarExtras, topBarSlot)}
      <GameTable
        tid='bw-root'
        className={styles.table}
        top={
          <section
            className={styles.seat}
            data-position='top'
            data-turn={(currentPlayerId === opponent && !matchOver) || undefined}
            aria-label={t('borderwatch.playerArea', { name: getUsername(opponent) })}
            {...testId('bw-panel-opp')}
          >
            <PlayerPlate
              playerId={opponent}
              name={getUsername(opponent)}
              info={players.find(p => p.id === opponent)}
              isTurn={currentPlayerId === opponent && !matchOver}
              orders={oppOrders}
              ordersMode={ordersMode}
              champion={state.champion_played[opponent] ?? false}
              posts={state.posts.filter(p => p.owner === opponent).length}
              tid='bw-opp'
            >
              {ordersMode && (
                <span className={styles.chip} {...testId('bw-opp-hand-orders')}>
                  {t('borderwatch.handOrders', { count: state.hand_orders[opponent] ?? 0 })}
                </span>
              )}
            </PlayerPlate>
            <div className={styles.oppHand}>
              <OpponentHand
                renderBack={renderTroopBack}
                count={state.hand_counts[opponent] ?? 0}
                anchorName={handAnchor(opponent)}
                enterFrom={drawSource(opponent)}
                label={t('borderwatch.opponentHand', {
                  name: getUsername(opponent),
                  count: state.hand_counts[opponent] ?? 0,
                })}
              />
            </div>
          </section>
        }
        board={
          <BoardStage
            label={t('borderwatch.board')}
            maxFitScale={1.4}
            maxZoom={3}
            insets={{ bottom: statusHeight }}
            tid='bw-stage'
          >
            <Board
              state={state}
              self={self}
              opponent={opponent}
              selfName={
                isSpectator
                  ? t('borderwatch.sideOf', { name: getUsername(self) })
                  : t('borderwatch.yourSide')
              }
              opponentName={t('borderwatch.sideOf', { name: getUsername(opponent) })}
              selfIsViewer={!isSpectator}
              getUsername={getUsername}
              interaction={interaction}
              cardIds={ids.board}
              captures={captureStates(captureFeed)}
            />
          </BoardStage>
        }
        objects={supply}
        bottom={
          <section
            className={styles.seat}
            data-position='bottom'
            data-turn={(currentPlayerId === self && !matchOver) || undefined}
            aria-label={t('borderwatch.playerArea', { name: getUsername(self) })}
            {...testId(isSpectator ? 'bw-panel-self' : 'bw-local-panel')}
          >
            <div className={styles.seatInfo}>
              {status}
              <PlayerPlate
                playerId={self}
                name={getUsername(self)}
                info={players.find(p => p.id === self)}
                isTurn={currentPlayerId === self && !matchOver}
                orders={myOrders}
                ordersMode={ordersMode}
                champion={state.champion_played[self] ?? false}
                posts={state.posts.filter(p => p.owner === self).length}
                tid='bw-self'
              />
            </div>
            <div className={styles.handArea}>
              {isSpectator ? (
                <OpponentHand
                  renderBack={renderTroopBack}
                  count={state.hand_counts[self] ?? 0}
                  anchorName={handAnchor(self)}
                  enterFrom={drawSource(self)}
                  label={t('borderwatch.opponentHand', {
                    name: getUsername(self),
                    count: state.hand_counts[self] ?? 0,
                  })}
                />
              ) : (
                <CardHand
                  cards={handOrder.cards}
                  renderCard={(c, entry) => (
                    <CardFace
                      card={c}
                      selected={entry.id === selectedHandId || returnIds.includes(entry.id)}
                      tid={`bw-hand-${ids.hand.findIndex(h => h.id === entry.id)}`}
                    />
                  )}
                  label={t('borderwatch.yourHand', {
                    count: ids.hand.length,
                    limit: state.hand_limit,
                  })}
                  selectedId={returning ? null : selectedHandId}
                  selectedIds={returning ? returnIds : undefined}
                  onSelect={onHandSelect}
                  inactive={!(canPlay || (returning && !pending))}
                  anchorName={handAnchor(localPlayerId)}
                  renderCaption={caption}
                  emptyLabel={t('borderwatch.handEmpty')}
                  onReorder={handOrder.reorder}
                  movedLabel={(position, count) => t('game.handSort.moved', { position, count })}
                  reorderHint={t('game.handSort.reorderNote')}
                  toolbar={
                    <HandSortMenu
                      mode={handOrder.mode}
                      modes={handOrder.modes}
                      onChange={handOrder.setMode}
                    />
                  }
                />
              )}
            </div>
          </section>
        }
      />
    </CardTable>
  )
}

/** Small disclosure for secondary table info (order limit, legend). */
function NotesToggle({
  label,
  flagged,
  children,
}: {
  label: string
  flagged: boolean
  children: ReactNode
}) {
  const [open, setOpen] = useState(false)
  const panelId = useId()
  const rootRef = useRef<HTMLDivElement | null>(null)

  useEffect(() => {
    if (!open) return
    const onDown = (e: PointerEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', onDown)
    return () => document.removeEventListener('pointerdown', onDown)
  }, [open])

  return (
    <div ref={rootRef} className={styles.notes}>
      <button
        type='button'
        className={styles.notesToggle}
        onKeyDown={e => {
          if (e.key === 'Escape' && open) {
            e.stopPropagation()
            setOpen(false)
          }
        }}
        aria-expanded={open}
        aria-controls={panelId}
        aria-label={label}
        title={label}
        data-flagged={flagged || undefined}
        onClick={() => setOpen(o => !o)}
        {...testId('bw-notes-toggle')}
      >
        <Icon name='info' size='lg' />
      </button>
      <section
        id={panelId}
        className={styles.notesPanel}
        aria-label={label}
        hidden={!open}
        {...testId('bw-notes')}
      >
        {children}
      </section>
    </div>
  )
}

// ---------------------------------------------------------------------------
// Player header
// ---------------------------------------------------------------------------

interface PlateProps {
  playerId: string
  name: string
  info?: PlayerInfo
  isTurn: boolean
  orders: number
  ordersMode: boolean
  champion: boolean
  posts: number
  tid: string
  children?: ReactNode
}

/** Name and counters of a seat, compact enough to sit beside a hand. */
function PlayerPlate({
  playerId,
  name,
  info,
  isTurn,
  orders,
  ordersMode,
  champion,
  posts,
  tid,
  children,
}: PlateProps) {
  const { t } = useTranslation()
  return (
    <header className={styles.plate}>
      <span className={styles.plateName}>
        <span className={styles.turnDot} aria-hidden='true' />
        <SeatReaction playerId={playerId}>
          <Avatar playerId={playerId} spec={avatarFromList(info)} size='sm' />
        </SeatReaction>
        <span className={styles.playerName}>{name}</span>
        {isTurn && <span className={styles.turnChip}>{t('borderwatch.turn')}</span>}
      </span>
      <span className={styles.stats}>
        {info?.is_bot && (
          <span className={styles.chip}>
            {t('borderwatch.bot', { profile: info.bot_profile ?? '' })}
          </span>
        )}
        <span className={styles.chip} {...testId(`${tid}-posts`)}>
          {t('borderwatch.postsSecured', { count: posts })}
        </span>
        {ordersMode && (
          <span className={styles.chip} {...testId(`${tid}-orders`)}>
            {t('borderwatch.ordersPlayed', { count: orders })}
          </span>
        )}
        {ordersMode && champion && (
          <span className={styles.chip} {...testId(`${tid}-champion`)}>
            {t('borderwatch.championUsed')}
          </span>
        )}
        {children}
      </span>
    </header>
  )
}

// ---------------------------------------------------------------------------
// Text helpers
// ---------------------------------------------------------------------------

interface HintInput {
  state: BorderwatchState
  t: TFunction
  cardName: (c: string) => string
  flow: Flow
  isMyTurn: boolean
  pending: boolean
  mustPass: boolean
  returnCount: number
  returnSelected: number
  waitingFor: string
  canClaimAny: boolean
}

function hintText(h: HintInput): string {
  const { state, t } = h
  if (!h.isMyTurn) return t('borderwatch.hint.waiting', { name: h.waitingFor })
  if (h.pending) return t('borderwatch.hint.sending')
  switch (state.phase) {
    case 'draw':
      return t('borderwatch.hint.draw')
    case 'scout_draw':
      return t('borderwatch.hint.scoutDraw', { count: state.scout_left })
    case 'scout_return':
      return t('borderwatch.hint.scoutReturn', { count: h.returnCount })
  }
  if (h.flow.step === 'dest') {
    const card = h.cardName(h.flow.target)
    return h.flow.card === 'ORD_REDEPLOY'
      ? t('borderwatch.hint.redeployDest', { card })
      : t('borderwatch.hint.defectorDest', { card })
  }
  if (h.flow.step === 'card') {
    const card = h.cardName(h.flow.card)
    const kind = cardKind(h.flow.card)
    switch (kind) {
      case 'troop':
      case 'wild':
        return t('borderwatch.hint.place', { card })
      case 'terrain':
        return t('borderwatch.hint.terrain', { card })
      case 'scout':
        return t('borderwatch.hint.scout')
      case 'redeploy':
      case 'ambush':
      case 'defector':
        return t(`borderwatch.hint.${kind}`)
    }
  }
  if (h.mustPass) return t('borderwatch.hint.mustPass')
  if (h.canClaimAny) return t('borderwatch.hint.claimOrPlay')
  return t('borderwatch.hint.play')
}

function postNumber(post: number | undefined): number {
  return (post ?? 0) + 1
}

/** Sentence for the aria-live region describing the last move. @package */
export function describeLastAction(
  la: LastAction | null,
  getUsername: (id: string) => string,
  cardName: (c: string) => string,
  t: TFunction,
): string {
  if (!la) return ''
  const name = getUsername(la.player_id)
  const card = la.card ? cardName(la.card) : ''
  const target = la.target ? cardName(la.target) : ''
  const deck = la.deck ? t(`borderwatch.deckName.${la.deck}`) : ''
  switch (la.action) {
    case 'claim':
      return t('borderwatch.log.claim', { name, n: postNumber(la.post) })
    case 'pass':
      return t('borderwatch.log.pass', { name })
    case 'draw':
      return t('borderwatch.log.draw', { name, deck })
    case 'scout_draw':
      return t('borderwatch.log.scoutDraw', { name, deck })
    case 'scout_return':
      return t('borderwatch.log.scoutReturn', { name, count: la.decks?.length ?? 2 })
    case 'timeout':
      return t('borderwatch.log.timeout', { name })
    case 'play': {
      const kind = la.card ? cardKind(la.card) : 'unknown'
      const n = postNumber(la.post)
      switch (kind) {
        case 'terrain':
          return t('borderwatch.log.terrain', { name, card, n })
        case 'scout':
          return t('borderwatch.log.scout', { name })
        case 'ambush':
          return t('borderwatch.log.ambush', { name, target, n })
        case 'redeploy':
          return la.to_post === -1
            ? t('borderwatch.log.redeployDiscard', { name, target, n })
            : t('borderwatch.log.redeploy', { name, target, n, to: postNumber(la.to_post) })
        case 'defector':
          return t('borderwatch.log.defector', { name, target, n, to: postNumber(la.to_post) })
        default:
          return t('borderwatch.log.play', { name, card, n })
      }
    }
  }
  return ''
}

function gameOverText(
  state: BorderwatchState,
  getUsername: (id: string) => string,
  t: TFunction,
): string {
  const winner = state.winner_id ? getUsername(state.winner_id) : ''
  switch (state.win_reason) {
    case 'line':
      return t('borderwatch.gameOver.line', { name: winner })
    case 'majority':
      return t('borderwatch.gameOver.majority', { name: winner })
    case 'stalemate':
      return winner
        ? t('borderwatch.gameOver.stalemateWin', { name: winner })
        : t('borderwatch.gameOver.stalemate')
    case 'forfeit': {
      const loser = state.players.find(p => p !== state.winner_id) ?? ''
      return t('borderwatch.gameOver.forfeit', { name: winner, loser: getUsername(loser) })
    }
  }
  return winner
    ? t('borderwatch.gameOver.winner', { name: winner })
    : t('borderwatch.gameOver.draw')
}
