import { useState } from 'react'
import { usePlayerSettingChange } from '@/hooks/usePlayerSettingChange'
import { useSettingsStore } from '@/stores/settingsStore'
import { type HandSortKeys, type HandSortMode, moveId, orderHand } from './handOrder'
import type { CardEntry } from './types'

/** What `useHandOrder` gives a game: the ordered hand and its controls. */
export interface HandOrder<T> {
  /** The hand in display order; pass it to `CardHand` as `cards`. */
  cards: CardEntry<T>[]
  mode: HandSortMode
  /** Orders this game offers, in menu order. */
  modes: readonly HandSortMode[]
  setMode: (mode: HandSortMode) => void
  /** Moves a card to a display index; pass it to `CardHand` as `onReorder`. */
  reorder: (id: string, toIndex: number) => void
}

/**
 * Orders the local player's hand by the sort they chose for this game,
 * remembered in the `hand_sort` player setting (so it follows them across
 * devices). Dragging or keyboard reordering switches this table to the
 * player's own order on top of that: it is never stored (card ids are per
 * session), and picking a sort in the menu drops it. Selection is by card
 * id, so it follows a card wherever it moves.
 */
export function useHandOrder<T>(
  gameId: string,
  entries: readonly CardEntry<T>[],
  keys: HandSortKeys<T>,
  modes: readonly HandSortMode[],
): HandOrder<T> {
  const stored = useSettingsStore(s => s.settings.hand_sort?.[gameId])
  const sorted: HandSortMode = stored && modes.includes(stored) ? stored : 'drawn'
  const [manual, setManual] = useState<string[] | null>(null)
  const change = usePlayerSettingChange()
  const mode: HandSortMode = manual ? 'manual' : sorted
  const cards = orderHand(entries, mode, keys, manual ?? [])

  return {
    cards,
    mode,
    modes,
    setMode: next => {
      if (next === 'manual') {
        // Manual starts from what the player sees now.
        setManual(cards.map(c => c.id))
        return
      }
      setManual(null)
      if (next === sorted) return
      const all = useSettingsStore.getState().settings.hand_sort ?? {}
      change('hand_sort', { ...all, [gameId]: next })
    },
    reorder: (id, toIndex) =>
      setManual(
        moveId(
          cards.map(c => c.id),
          id,
          toIndex,
        ),
      ),
  }
}
