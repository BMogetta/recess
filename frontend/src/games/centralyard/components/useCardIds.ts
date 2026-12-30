import { useMemo, useRef } from 'react'
import { type CardEntry, matchStableIds } from '@/ui/cards'
import { type CardName, type CentralYardState, GUARD } from './types'

/** @package */
export const DECK_ANCHOR = 'cy:deck'
/** @package */
export const DISCARD_ANCHOR = 'cy:discard'
/** @package */
export const MARKET_ANCHOR = 'cy:market'

/** @package */
export function handAnchor(playerId: string): string {
  return `cy:hand:${playerId}`
}

/** @package */
export function favorsAnchor(playerId: string): string {
  return `cy:favors:${playerId}`
}

interface Item {
  id: string
  value: string
}

interface Tracked {
  round: number
  market: (Item | null)[]
  hand: Item[]
  favors: Record<string, Item[]>
  discard: Item[]
  next: number
}

/** @package */
export interface CardIds {
  market: (CardEntry<CardName> | null)[]
  hand: CardEntry<CardName>[]
  favors: Record<string, CardEntry<CardName>[]>
  discard: CardEntry<CardName>[]
}

/**
 * The state has no card identities, so this gives cards stable ids across
 * updates and hands the same id to a card that moved between zones. The card
 * kit then flies it: market to hand on a take, hand to market on an exchange,
 * market to favors on take-all-guards, hand to discard on a sale, and deck to
 * market on a refill. Moves into hidden zones (the opponent's hand) use the
 * zone anchors instead.
 *
 * @package
 */
export function useCardIds(state: CentralYardState, localPlayerId: string): CardIds {
  const tracked = useRef<Tracked | null>(null)
  const hand = (state.hands[localPlayerId] ?? []) as CardName[]
  const key = JSON.stringify([
    state.round,
    state.market,
    hand,
    state.favors,
    state.discard.length,
    state.last_action,
  ])

  // biome-ignore lint/correctness/useExhaustiveDependencies: keyed by content, not object identity
  return useMemo(() => {
    const prev: Tracked =
      tracked.current && tracked.current.round === state.round
        ? tracked.current
        : {
            round: state.round,
            market: [],
            hand: [],
            favors: {},
            discard: [],
            next: tracked.current?.next ?? 0,
          }
    let next = prev.next
    const newId = () => `cy${next++}`
    const pool = new Map<string, string[]>()
    const release = (it: Item) => pool.set(it.value, [...(pool.get(it.value) ?? []), it.id])
    const claim = (value: string): string | undefined => {
      const ids = pool.get(value)
      return ids && ids.length > 0 ? ids.shift() : undefined
    }

    // Departures first, so arrivals elsewhere can claim their ids.
    const market: (Item | null)[] = state.market.map((card, i) => {
      const old = prev.market[i]
      if (old && old.value === card) return old
      if (old) release(old)
      return null
    })
    const handMatch = matchStableIds(
      prev.hand.map(h => ({ id: h.id, value: h.value })),
      hand as string[],
      () => '',
    )
    for (const r of handMatch.removed) release({ id: r.id, value: r.value })
    const favors: Record<string, Item[]> = {}
    for (const pid of state.players) {
      const old = prev.favors[pid] ?? []
      const count = state.favors[pid] ?? 0
      favors[pid] = old.slice(0, count)
      for (const it of old.slice(count)) release(it)
    }

    // Arrivals: hand cards come from the market, favors from market guards,
    // market cards from a hand or favors zone (exchange) or the deck.
    const handItems = handMatch.items.map(h => ({
      id: h.id || claim(h.value) || newId(),
      value: h.value,
    }))
    for (const pid of state.players) {
      const count = state.favors[pid] ?? 0
      while (favors[pid].length < count) {
        favors[pid].push({ id: claim(GUARD) || newId(), value: GUARD })
      }
    }
    const marketItems = state.market.map((card, i) => {
      if (market[i]) return market[i]
      if (!card) return null
      return { id: claim(card) || newId(), value: card }
    })
    const discard: Item[] = state.discard.map((card, i) => {
      const old = prev.discard[i]
      if (old && old.value === card) return old
      return { id: claim(card) || newId(), value: card }
    })

    const known = new Set([
      ...prev.market.filter(Boolean).map(m => (m as Item).id),
      ...prev.hand.map(h => h.id),
      ...Object.values(prev.favors).flatMap(f => f.map(i => i.id)),
      ...prev.discard.map(d => d.id),
    ])
    tracked.current = {
      round: state.round,
      market: marketItems,
      hand: handItems,
      favors,
      discard,
      next,
    }

    const actor = state.last_action?.player_id
    const current = state.players.find(p => p === actor) ? actor : undefined
    // Who acts next takes cards out of the market: the player to move.
    const mover = state.players.find(p => p !== actor) ?? state.players[0]
    const marketEnter =
      state.last_action?.action === 'exchange' && current && current !== localPlayerId
        ? handAnchor(current)
        : DECK_ANCHOR

    return {
      market: marketItems.map(m =>
        m
          ? {
              id: m.id,
              data: m.value as CardName,
              enterFrom: known.has(m.id) ? undefined : marketEnter,
              exitTo: m.value === GUARD ? favorsAnchor(mover) : handAnchor(mover),
            }
          : null,
      ),
      hand: handItems.map(h => ({
        id: h.id,
        data: h.value as CardName,
        enterFrom: DECK_ANCHOR,
        exitTo: DISCARD_ANCHOR,
      })),
      favors: Object.fromEntries(
        Object.entries(favors).map(([pid, items]) => [
          pid,
          items.map(it => ({
            id: it.id,
            data: GUARD as CardName,
            enterFrom: DECK_ANCHOR,
            exitTo: MARKET_ANCHOR,
          })),
        ]),
      ),
      discard: discard.map(d => ({
        id: d.id,
        data: d.value as CardName,
        enterFrom: current ? handAnchor(current) : undefined,
      })),
    }
  }, [key, localPlayerId])
}
