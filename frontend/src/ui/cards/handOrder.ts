import type { CardEntry } from './types'

/**
 * How a player's own hand is ordered. `drawn` keeps the order the game
 * deals; `manual` is the player's own drag or keyboard order; the rest sort
 * by a key each game defines (a game offers only the orders that make sense
 * for it). Stored per game in the `hand_sort` player setting.
 */
export type HandSortMode = 'drawn' | 'value' | 'suit' | 'type' | 'manual'

/** Sort key of a card: compared element by element, numbers before strings. */
export type HandSortKey<T> = (card: T) => readonly (number | string)[]

/** A game's sorted orders, each with the key it sorts by. */
export type HandSortKeys<T> = Partial<Record<'value' | 'suit' | 'type', HandSortKey<T>>>

function compareKeys(a: readonly (number | string)[], b: readonly (number | string)[]): number {
  for (let i = 0; i < Math.max(a.length, b.length); i++) {
    const x = a[i]
    const y = b[i]
    if (x === y) continue
    if (x === undefined) return -1
    if (y === undefined) return 1
    if (typeof x === 'number' && typeof y === 'number') return x - y
    if (typeof x === 'number') return -1
    if (typeof y === 'number') return 1
    return x < y ? -1 : 1
  }
  return 0
}

/**
 * The hand in display order. Sorting is stable (equal cards keep draw
 * order). The manual order lists card ids; cards it does not know yet (just
 * drawn) follow in draw order. A mode the game has no key for keeps draw
 * order.
 */
export function orderHand<T>(
  entries: readonly CardEntry<T>[],
  mode: HandSortMode,
  keys: HandSortKeys<T>,
  manual: readonly string[] = [],
): CardEntry<T>[] {
  if (mode === 'drawn') return [...entries]
  if (mode === 'manual') {
    const rank = new Map(manual.map((id, i) => [id, i]))
    const known = entries.filter(e => rank.has(e.id))
    const fresh = entries.filter(e => !rank.has(e.id))
    known.sort((a, b) => (rank.get(a.id) ?? 0) - (rank.get(b.id) ?? 0))
    return [...known, ...fresh]
  }
  const key = keys[mode]
  if (!key) return [...entries]
  return entries
    .map((e, i) => ({ e, i, k: key(e.data) }))
    .sort((a, b) => compareKeys(a.k, b.k) || a.i - b.i)
    .map(x => x.e)
}

/** `ids` with `id` moved to `toIndex` (clamped); unchanged when absent. */
export function moveId(ids: readonly string[], id: string, toIndex: number): string[] {
  const from = ids.indexOf(id)
  if (from < 0) return [...ids]
  const next = ids.filter(x => x !== id)
  const to = Math.max(0, Math.min(next.length, toIndex))
  next.splice(to, 0, id)
  return next
}

/**
 * Index a dragged card lands at, from the drop point's x and the centres of
 * the other cards (in display order, the dragged card left out).
 */
export function dropIndex(pointX: number, otherCentres: readonly number[]): number {
  let i = 0
  while (i < otherCentres.length && pointX > otherCentres[i]) i++
  return i
}
