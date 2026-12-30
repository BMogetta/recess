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

/** Key of one player's side of a post in `CardIds.board`. @package */
export function sideKey(post: number, playerId: string): string {
  return `${post}:${playerId}`
}

interface Item {
  id: string
  value: string
}

interface Tracked {
  hand: Item[]
  discard: Item[]
  board: Record<string, Item[]>
  next: number
}

/** @package */
export interface CardIds {
  hand: CardEntry<string>[]
  discard: CardEntry<string>[]
  /** Cards on each post side, keyed by `sideKey(post, player)`, oldest first. */
  board: Record<string, CardEntry<string>[]>
}

/** Cards that go to the discard pile when played (everything but board cards). */
function discardsOnPlay(card: string): boolean {
  const kind = cardKind(card)
  return kind === 'scout' || kind === 'redeploy' || kind === 'ambush' || kind === 'defector'
}

/** Ids by card value, handed out in order, for cards that left one zone. */
class Released {
  private byValue = new Map<string, string[]>()

  add(items: Item[]) {
    for (const r of items) {
      this.byValue.set(r.value, [...(this.byValue.get(r.value) ?? []), r.id])
    }
  }

  take(value: string): string | undefined {
    return this.byValue.get(value)?.shift()
  }
}

/**
 * Card ids repeat (two identical Guard Champions, and a card can leave and
 * come back with a Scout Report), so this gives hand, board and discard cards
 * stable ids across updates. A card keeps its id when it moves between
 * zones, so the card kit flies it: hand to post side when played, post to
 * post with Redeploy or Defector, post or hand to the discard pile. Drawn
 * cards enter from their deck; an opponent's new board card enters from
 * their hidden hand.
 *
 * @package
 */
export function useCardIds(state: BorderwatchState, localPlayerId: string): CardIds {
  const tracked = useRef<Tracked | null>(null)
  const hand = state.hands[localPlayerId] ?? []
  const sides = state.posts.flatMap((post, i) =>
    state.players.map(p => [sideKey(i, p), post.sides[p]?.cards ?? []] as const),
  )
  const key = JSON.stringify([hand, state.discard, sides])

  // biome-ignore lint/correctness/useExhaustiveDependencies: keyed by content, not object identity
  return useMemo(() => {
    const first = tracked.current === null
    const prev: Tracked = tracked.current ?? { hand: [], discard: [], board: {}, next: 0 }
    let next = prev.next
    const newId = () => `bw${next++}`

    const handMatch = matchStableIds(prev.hand, hand, () => '')
    const fromHand = new Released()
    fromHand.add(handMatch.removed)
    const handItems = handMatch.items.map(h => ({ id: h.id || newId(), value: h.value }))

    // Board removals first, so a card moved between posts keeps its id.
    const boardMatches = sides.map(
      ([k, cards]) => [k, matchStableIds(prev.board[k] ?? [], [...cards], () => '')] as const,
    )
    const fromBoard = new Released()
    for (const [, m] of boardMatches) fromBoard.add(m.removed)

    const board: Record<string, Item[]> = {}
    const entering: Record<string, Set<string>> = {}
    for (const [k, m] of boardMatches) {
      entering[k] = new Set()
      board[k] = m.items.map(item => {
        if (item.id) return item
        const id = fromBoard.take(item.value) ?? fromHand.take(item.value) ?? newId()
        entering[k].add(id)
        return { id, value: item.value }
      })
    }

    const discard: Item[] = state.discard.map((card, i) => {
      const old = prev.discard[i]
      if (old && old.value === card) return old
      return { id: fromBoard.take(card) ?? fromHand.take(card) ?? newId(), value: card }
    })

    tracked.current = { hand: handItems, discard, board, next }

    const boardEntries: Record<string, CardEntry<string>[]> = {}
    for (const [k, items] of Object.entries(board)) {
      const player = k.slice(k.indexOf(':') + 1)
      boardEntries[k] = items.map(item => ({
        id: item.id,
        data: item.value,
        // A card nobody saw leave a zone (the opponent played it) comes out
        // of that player's hidden hand. Nothing flies on the first render.
        enterFrom: !first && entering[k].has(item.id) ? handAnchor(player) : undefined,
      }))
    }

    return {
      hand: handItems.map(h => ({
        id: h.id,
        data: h.value,
        enterFrom: deckOf(h.value) === 'order' ? ORDER_DECK_ANCHOR : TROOP_DECK_ANCHOR,
        exitTo: discardsOnPlay(h.value) ? DISCARD_ANCHOR : undefined,
      })),
      discard: discard.map(d => ({ id: d.id, data: d.value })),
      board: boardEntries,
    }
  }, [key, localPlayerId])
}
