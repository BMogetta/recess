export interface IdentifiedValue<V> {
  id: string
  value: V
}

export interface MatchResult<V> {
  items: IdentifiedValue<V>[]
  /** Ids from `prev` that found no match in `next`. */
  removed: IdentifiedValue<V>[]
}

/**
 * Gives stable ids to a list whose items have no identity of their own (a
 * hand of card names, with duplicates). Each item of `next` reuses the id of
 * the first unused equal item of `prev`; unmatched items get `makeId()`.
 * Ids in `avoid` are matched last, so a card the caller already moved
 * elsewhere is the one considered removed.
 */
export function matchStableIds<V>(
  prev: IdentifiedValue<V>[],
  next: V[],
  makeId: (value: V) => string,
  avoid: ReadonlySet<string> = new Set(),
  equals: (a: V, b: V) => boolean = Object.is,
): MatchResult<V> {
  const pool = [...prev.filter(p => !avoid.has(p.id)), ...prev.filter(p => avoid.has(p.id))]
  const used = new Set<string>()
  const items = next.map(value => {
    const match = pool.find(p => !used.has(p.id) && equals(p.value, value))
    if (match) {
      used.add(match.id)
      return { id: match.id, value }
    }
    return { id: makeId(value), value }
  })
  return { items, removed: prev.filter(p => !used.has(p.id)) }
}
