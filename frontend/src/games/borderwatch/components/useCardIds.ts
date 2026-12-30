import { useMemo, useRef } from 'react'
import { type CardEntry, matchStableIds } from '@/ui/cards'
import { type BorderwatchState, cardKind, deckOf } from './types'

/** @package */
export const TROOP_DECK_ANCHOR = 'bw:deck:troop'
/** @package */
export const ORDER_DECK_ANCHOR = 'bw:deck:order'
/** @package */
export const DISCARD_ANCHOR = 'bw:discard'

/** @package */
export function handAnchor(playerId: string): string {
  return `bw:hand:${playerId}`
}

interface Item {
  id: string
  value: string
}

interface Tracked {
  hand: Item[]
  discard: Item[]
  next: number
}

/** @package */
export interface CardIds {
  hand: CardEntry<string>[]
  discard: CardEntry<string>[]
}

/** Cards that go to the discard pile when played (everything but board cards). */
function discardsOnPlay(card: string): boolean {
  const kind = cardKind(card)
  return kind === 'scout' || kind === 'redeploy' || kind === 'ambush' || kind === 'defector'
}

/**
 * Card ids repeat (two identical Guard Champions, and a card can leave and
 * come back with a Scout Report), so this gives hand and discard cards stable
 * ids across updates. A maneuver played from hand keeps its id into the
 * discard pile, so the card kit flies it there; drawn cards enter from their
 * deck.
 *
 * @package
 */
export function useCardIds(state: BorderwatchState, localPlayerId: string): CardIds {
  const tracked = useRef<Tracked | null>(null)
  const hand = state.hands[localPlayerId] ?? []
  const key = JSON.stringify([hand, state.discard])

  // biome-ignore lint/correctness/useExhaustiveDependencies: keyed by content, not object identity
  return useMemo(() => {
    const prev: Tracked = tracked.current ?? { hand: [], discard: [], next: 0 }
    let next = prev.next
    const newId = () => `bw${next++}`

    const handMatch = matchStableIds(prev.hand, hand, () => '')
    const released = new Map<string, string[]>()
    for (const r of handMatch.removed) {
      released.set(r.value, [...(released.get(r.value) ?? []), r.id])
    }
    const handItems = handMatch.items.map(h => ({ id: h.id || newId(), value: h.value }))

    const discard: Item[] = state.discard.map((card, i) => {
      const old = prev.discard[i]
      if (old && old.value === card) return old
      const reuse = released.get(card)?.shift()
      return { id: reuse ?? newId(), value: card }
    })

    tracked.current = { hand: handItems, discard, next }

    return {
      hand: handItems.map(h => ({
        id: h.id,
        data: h.value,
        enterFrom: deckOf(h.value) === 'order' ? ORDER_DECK_ANCHOR : TROOP_DECK_ANCHOR,
        exitTo: discardsOnPlay(h.value) ? DISCARD_ANCHOR : undefined,
      })),
      discard: discard.map(d => ({ id: d.id, data: d.value })),
    }
  }, [key, localPlayerId])
}
