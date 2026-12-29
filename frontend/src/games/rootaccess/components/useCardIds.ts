import { useMemo, useRef } from 'react'
import { type CardEntry, matchStableIds } from '@/ui/cards'
import type { CardName } from './CardDisplay'

/** @package */
export interface DiscardItem {
  player_id: string
  card: CardName
}

interface Tracked {
  hand: { id: string; value: CardName }[]
  discard: { id: string; value: DiscardItem }[]
  next: number
}

/** @package */
export const DECK_ANCHOR = 'ra:deck'

/** @package */
export const LOCAL_HAND_ANCHOR = 'ra:hand:local'

/** @package */
export function handAnchor(playerId: string): string {
  return `ra:hand:${playerId}`
}

/**
 * Root Access state has no card ids: hands are lists of names and the
 * discard is a list of (player, card). This keeps ids stable across server
 * updates so the card kit can animate real movements:
 * - hand cards keep their id while they stay in hand (duplicates included);
 * - a card the local player discards keeps its hand id on the discard pile,
 *   so it flies from the hand to the pile;
 * - opponents' discards fly out of that opponent's hand anchor;
 * - drawn cards come out of the deck.
 *
 * `pendingId` is a hand card already shown on the pile optimistically; when
 * duplicates make it ambiguous which copy left, that one is chosen.
 *
 * @package
 */
export function useRootAccessCardIds(
  hand: CardName[],
  discard: DiscardItem[],
  localPlayerId: string,
  pendingId: string | null,
): { hand: CardEntry<CardName>[]; discard: CardEntry<CardName>[] } {
  const tracked = useRef<Tracked>({ hand: [], discard: [], next: 0 })
  const handKey = hand.join(',')
  const discardKey = discard.map(d => `${d.player_id}:${d.card}`).join(',')

  // biome-ignore lint/correctness/useExhaustiveDependencies: keyed by content, not array identity
  return useMemo(() => {
    const t = tracked.current
    const makeId = (prefix: string) => () => `${prefix}${t.next++}`
    const avoid = new Set(pendingId ? [pendingId] : [])

    const handMatch = matchStableIds(t.hand, hand, makeId('h'), avoid)
    // Hand cards that left this update, by name, for the discard to claim.
    const leftHand = [...handMatch.removed].sort(
      (a, b) => Number(b.id === pendingId) - Number(a.id === pendingId),
    )

    const discardItems: { id: string; value: DiscardItem }[] = []
    discard.forEach((item, i) => {
      const prev = t.discard[i]
      if (prev && prev.value.player_id === item.player_id && prev.value.card === item.card) {
        discardItems.push({ id: prev.id, value: item })
        return
      }
      if (item.player_id === localPlayerId) {
        const k = leftHand.findIndex(h => h.value === item.card)
        if (k >= 0) {
          discardItems.push({ id: leftHand[k].id, value: item })
          leftHand.splice(k, 1)
          return
        }
      }
      discardItems.push({ id: `d${t.next++}`, value: item })
    })

    tracked.current = { hand: handMatch.items, discard: discardItems, next: t.next }

    return {
      hand: handMatch.items.map(h => ({ id: h.id, data: h.value })),
      discard: discardItems.map(d => ({
        id: d.id,
        data: d.value.card,
        enterFrom: d.value.player_id === localPlayerId ? undefined : handAnchor(d.value.player_id),
        // Taken back off the pile (a replay stepping backwards): return to
        // the hand it came from.
        exitTo:
          d.value.player_id === localPlayerId ? LOCAL_HAND_ANCHOR : handAnchor(d.value.player_id),
      })),
    }
  }, [handKey, discardKey, localPlayerId, pendingId])
}
