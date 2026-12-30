import type { DiceCondition, MapSpace } from './types'

export interface Edge {
  a: string
  b: string
}

/** Connections come only from declared neighbours (either side may declare). */
export function mapEdges(spaces: Pick<MapSpace, 'id' | 'neighbors'>[]): Edge[] {
  const ids = new Set(spaces.map(s => s.id))
  const seen = new Set<string>()
  const edges: Edge[] = []
  for (const s of spaces) {
    for (const n of s.neighbors) {
      if (!ids.has(n) || n === s.id) continue
      const [a, b] = [s.id, n].sort()
      const key = `${a}|${b}`
      if (seen.has(key)) continue
      seen.add(key)
      edges.push({ a, b })
    }
  }
  return edges
}

export function connectedIds(id: string, edges: Edge[]): string[] {
  return edges.flatMap(e => (e.a === id ? [e.b] : e.b === id ? [e.a] : []))
}

type Rect = Pick<MapSpace, 'x' | 'y' | 'w' | 'h'>

/**
 * The shared stretch of border between two rectangles, if they touch. Returns
 * the segment in map coordinates, or null when they do not share an edge.
 */
export function sharedEdge(
  r1: Rect,
  r2: Rect,
  eps = 1e-6,
): { x1: number; y1: number; x2: number; y2: number } | null {
  const overlap = (a1: number, a2: number, b1: number, b2: number) =>
    [Math.max(a1, b1), Math.min(a2, b2)] as const
  // Vertical shared border.
  for (const [left, right] of [
    [r1, r2],
    [r2, r1],
  ] as const) {
    if (Math.abs(left.x + left.w - right.x) < eps) {
      const [y1, y2] = overlap(left.y, left.y + left.h, right.y, right.y + right.h)
      if (y2 - y1 > eps) return { x1: right.x, y1, x2: right.x, y2 }
    }
  }
  for (const [top, bottom] of [
    [r1, r2],
    [r2, r1],
  ] as const) {
    if (Math.abs(top.y + top.h - bottom.y) < eps) {
      const [x1, x2] = overlap(top.x, top.x + top.w, bottom.x, bottom.x + bottom.w)
      if (x2 - x1 > eps) return { x1, y1: bottom.y, x2, y2: bottom.y }
    }
  }
  return null
}

/** Visit order for Tab: breadth-first along connections from the start, then the rest. */
export function walkOrder(
  spaces: Pick<MapSpace, 'id' | 'neighbors'>[],
  edges: Edge[],
  startId?: string,
): string[] {
  const order: string[] = []
  const seen = new Set<string>()
  const starts = [startId, ...spaces.map(s => s.id)].filter((x): x is string => !!x)
  for (const start of starts) {
    if (seen.has(start)) continue
    const queue = [start]
    seen.add(start)
    while (queue.length > 0) {
      const id = queue.shift() as string
      order.push(id)
      for (const n of connectedIds(id, edges).sort()) {
        if (!seen.has(n)) {
          seen.add(n)
          queue.push(n)
        }
      }
    }
  }
  return order
}

const RELATION_WORDS: Record<string, string> = {
  '=': 'equals',
  '<': 'is less than',
  '>': 'is greater than',
  '>=': 'at least',
  '<=': 'at most',
}

const RELATION_GLYPHS: Record<string, string> = {
  '=': '=',
  '<': '<',
  '>': '>',
  '>=': '≥',
  '<=': '≤',
}

/** Short visual form of a dice condition. */
export function conditionText(c: DiceCondition): string {
  const g = RELATION_GLYPHS[c.relation]
  if (c.kind === 'pair') return `⚀ ${g} ⚀`
  if (c.kind === 'sum') return `Σ ${g} ${c.target}`
  return `⚀ ${g} ${c.target}`
}

/** Spoken form of a dice condition. */
export function conditionWords(c: DiceCondition): string {
  const w = RELATION_WORDS[c.relation]
  if (c.kind === 'pair') return `die ${w} die`
  if (c.kind === 'sum') return `sum ${w} ${c.target}`
  return `die ${w} ${c.target}`
}
