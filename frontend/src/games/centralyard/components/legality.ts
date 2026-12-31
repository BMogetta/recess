import {
  type BonusTier,
  type CardName,
  type CentralYardState,
  type GoodName,
  GUARD,
  HAND_LIMIT,
  isGood,
  minSale,
  tierForSale,
} from './types'

// Advisory move checks for the UI. The server is authoritative: these only
// decide which buttons are enabled and which hint to show, from the filtered
// state the client already has.

/** What the local player has picked. @package */
export interface Selection {
  /** Market slot indexes. */
  market: number[]
  /** Card names of the selected hand cards. */
  hand: CardName[]
  /** Bribed guards from the favors zone offered in an exchange. */
  guards: number
}

/** @package */
export const EMPTY_SELECTION: Selection = { market: [], hand: [], guards: 0 }

/** @package */
export type Intent =
  | { kind: 'take_good'; slot: number }
  | { kind: 'take_guards' }
  | { kind: 'exchange'; takeSlots: number[]; give: CardName[] }
  | { kind: 'sell'; good: GoodName; count: number }

/** @package */
export interface SellPreview {
  tokens: number[]
  bonusTier: BonusTier | null
}

/**
 * The move a selection describes. `intent` is null when nothing actionable is
 * selected; `problem` is an i18n key (under centralyard.hint) explaining why
 * the move would be rejected, or what is still missing.
 *
 * @package
 */
export interface Evaluation {
  intent: Intent | null
  problem: string | null
  sell?: SellPreview
}

/** @package */
export function handSize(state: CentralYardState, playerId: string): number {
  return state.hand_counts[playerId] ?? state.hands[playerId]?.length ?? 0
}

/** @package */
export function marketGuardSlots(state: CentralYardState): number[] {
  return state.market.flatMap((c, i) => (c === GUARD ? [i] : []))
}

/** @package */
export function evaluateSelection(
  state: CentralYardState,
  playerId: string,
  sel: Selection,
): Evaluation {
  const market = sel.market.map(i => state.market[i] ?? '')
  const hasMarket = market.length > 0
  const hasGive = sel.hand.length > 0 || sel.guards > 0

  if (!hasMarket && !hasGive) return { intent: null, problem: 'select' }

  // Take all bribed guards: every guard slot and nothing else.
  if (market.some(c => c === GUARD)) {
    if (hasGive || market.some(c => c !== GUARD)) {
      return { intent: null, problem: 'exchangeNoGuards' }
    }
    return { intent: { kind: 'take_guards' }, problem: null }
  }

  if (hasMarket && !hasGive) {
    if (market.length === 1) {
      const intent: Intent = { kind: 'take_good', slot: sel.market[0] }
      if (handSize(state, playerId) >= HAND_LIMIT) return { intent, problem: 'handFull' }
      return { intent, problem: null }
    }
    return { intent: null, problem: 'exchangePickGive' }
  }

  if (!hasMarket && sel.hand.length > 0 && sel.guards === 0) return evaluateSell(state, sel.hand)
  if (!hasMarket) return { intent: null, problem: 'exchangePickMarket' }

  // Exchange.
  const give: CardName[] = [
    ...sel.hand,
    ...Array.from({ length: sel.guards }, (): CardName => GUARD),
  ]
  const intent: Intent = {
    kind: 'exchange',
    takeSlots: [...sel.market].sort((a, b) => a - b),
    give,
  }
  if (market.length < 2) return { intent, problem: 'exchangeMin' }
  if (give.length !== market.length) return { intent, problem: 'exchangeCount' }
  const taken = new Set(market)
  if (sel.hand.some(c => taken.has(c))) return { intent, problem: 'exchangeSameType' }
  if (handSize(state, playerId) - sel.hand.length + market.length > HAND_LIMIT) {
    return { intent, problem: 'exchangeHandLimit' }
  }
  return { intent, problem: null }
}

function evaluateSell(state: CentralYardState, hand: CardName[]): Evaluation {
  const good = hand[0]
  if (!isGood(good) || hand.some(c => c !== good)) {
    return { intent: null, problem: 'sellOneType' }
  }
  const intent: Intent = { kind: 'sell', good, count: hand.length }
  const stack = state.goods_tokens[good] ?? []
  const tier = tierForSale(hand.length)
  const sell: SellPreview = {
    tokens: stack.slice(0, hand.length),
    bonusTier: tier && (state.bonus_counts[tier] ?? 0) > 0 ? tier : null,
  }
  if (hand.length < minSale(good)) return { intent, problem: 'sellMin', sell }
  return { intent, problem: null, sell }
}

/** Move payload for an intent, in the shape the engine parses. @package */
export function intentPayload(intent: Intent): Record<string, unknown> {
  switch (intent.kind) {
    case 'take_good':
      return { action: 'take_good', slot: intent.slot }
    case 'take_guards':
      return { action: 'take_guards' }
    case 'exchange':
      return { action: 'exchange', take_slots: intent.takeSlots, give: intent.give }
    case 'sell':
      return { action: 'sell', good: intent.good, count: intent.count }
  }
}

/**
 * Goods the hand holds enough of to sell right now (move hints). A sale
 * needs only the cards: an empty token stack still allows it.
 *
 * @package
 */
export function sellableGoods(hand: readonly CardName[]): Set<GoodName> {
  const counts = new Map<GoodName, number>()
  for (const c of hand) if (isGood(c)) counts.set(c, (counts.get(c) ?? 0) + 1)
  return new Set([...counts].filter(([g, n]) => n >= minSale(g)).map(([g]) => g))
}
