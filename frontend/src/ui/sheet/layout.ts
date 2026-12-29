// ---------------------------------------------------------------------------
// Layout helpers for freeform sheets: hexagon-shaped boards, rings of cells,
// and outlines (circle or hull) around groups of cells.
// ---------------------------------------------------------------------------

export interface Point {
  x: number
  y: number
}

export interface HexCell extends Point {
  /** Axial coordinates (pointy-top hexes, rows are constant r). */
  q: number
  r: number
  /** 0-based row from the top and position within that row. */
  row: number
  index: number
}

const SQRT3 = Math.sqrt(3)

/**
 * A hexagon-shaped board of `radius` rings around a centre cell, with
 * horizontal rows. Radius 3 gives rows of 4, 5, 6, 7, 6, 5, 4 (37 cells).
 * `spacing` is the distance between neighbouring cell centres.
 */
export function hexLayout(radius: number, spacing = 1): HexCell[] {
  const cells: HexCell[] = []
  for (let r = -radius; r <= radius; r++) {
    const qMin = Math.max(-radius, -r - radius)
    const qMax = Math.min(radius, -r + radius)
    for (let q = qMin; q <= qMax; q++) {
      cells.push({
        q,
        r,
        row: r + radius,
        index: q - qMin,
        x: spacing * (q + r / 2),
        y: spacing * (SQRT3 / 2) * r,
      })
    }
  }
  // Shift so the board starts at (0, 0).
  const minX = Math.min(...cells.map(c => c.x))
  const minY = Math.min(...cells.map(c => c.y))
  return cells.map(c => ({ ...c, x: c.x - minX, y: c.y - minY }))
}

/** The six axial directions, named for pointy-top hexes. */
export const HEX_DIRECTIONS = {
  east: [1, 0],
  west: [-1, 0],
  northEast: [1, -1],
  northWest: [0, -1],
  southEast: [0, 1],
  southWest: [-1, 1],
} as const satisfies Record<string, readonly [number, number]>

export type HexDirection = keyof typeof HEX_DIRECTIONS

export function hexNeighbor<T extends { q: number; r: number }>(
  cell: T,
  dir: HexDirection,
  cells: T[],
): T | undefined {
  const [dq, dr] = HEX_DIRECTIONS[dir]
  return cells.find(c => c.q === cell.q + dq && c.r === cell.r + dr)
}

/** All existing neighbours of an axial cell. */
export function hexNeighbors<T extends { q: number; r: number }>(cell: T, cells: T[]): T[] {
  return (Object.keys(HEX_DIRECTIONS) as HexDirection[])
    .map(d => hexNeighbor(cell, d, cells))
    .filter((c): c is T => c !== undefined)
}

/** `count` points evenly around a circle, starting at `startAngle` degrees (0 = east, clockwise on screen). */
export function ringLayout(center: Point, radius: number, count: number, startAngle = 0): Point[] {
  return Array.from({ length: count }, (_, i) => {
    const a = ((startAngle + (360 / count) * i) * Math.PI) / 180
    return { x: center.x + radius * Math.cos(a), y: center.y + radius * Math.sin(a) }
  })
}

export interface RingSpec {
  id: string
  center: Point
  radius: number
  count: number
  startAngle?: number
  /** Also place a cell at the ring's centre. */
  withCenter?: boolean
}

export interface ComposedCell extends Point {
  id: string
  groups: string[]
  /** Set when the cell is a ring's centre. */
  centerOf?: string
}

/**
 * Merges several rings into one set of cells. Points of different rings that
 * land within `epsilon` of each other become one shared cell in both groups.
 */
export function composeRings(rings: RingSpec[], epsilon = 1e-3): ComposedCell[] {
  const cells: ComposedCell[] = []
  const add = (p: Point, group: string, centerOf?: string) => {
    const hit = cells.find(c => Math.hypot(c.x - p.x, c.y - p.y) < epsilon)
    if (hit) {
      if (!hit.groups.includes(group)) hit.groups.push(group)
      return
    }
    cells.push({ id: `c${cells.length}`, x: p.x, y: p.y, groups: [group], centerOf })
  }
  for (const ring of rings) {
    for (const p of ringLayout(ring.center, ring.radius, ring.count, ring.startAngle ?? 0))
      add(p, ring.id)
    if (ring.withCenter) add(ring.center, ring.id, ring.id)
  }
  return cells
}

/** Smallest circle (about the centroid) that holds every point plus `pad`. */
export function enclosingCircle(
  points: Point[],
  pad: number,
): { cx: number; cy: number; r: number } {
  const cx = points.reduce((s, p) => s + p.x, 0) / points.length
  const cy = points.reduce((s, p) => s + p.y, 0) / points.length
  const r = Math.max(...points.map(p => Math.hypot(p.x - cx, p.y - cy))) + pad
  return { cx, cy, r }
}

/** Convex hull (monotone chain), counter-clockwise. */
export function convexHull(points: Point[]): Point[] {
  const pts = [...points].sort((a, b) => a.x - b.x || a.y - b.y)
  if (pts.length <= 2) return pts
  const cross = (o: Point, a: Point, b: Point) =>
    (a.x - o.x) * (b.y - o.y) - (a.y - o.y) * (b.x - o.x)
  const lower: Point[] = []
  for (const p of pts) {
    while (lower.length >= 2 && cross(lower[lower.length - 2], lower[lower.length - 1], p) <= 0)
      lower.pop()
    lower.push(p)
  }
  const upper: Point[] = []
  for (const p of [...pts].reverse()) {
    while (upper.length >= 2 && cross(upper[upper.length - 2], upper[upper.length - 1], p) <= 0)
      upper.pop()
    upper.push(p)
  }
  return lower.slice(0, -1).concat(upper.slice(0, -1))
}

/** A hull around round cells: the hull of points sampled around each cell, as an SVG path. */
export function hullPath(points: Point[], pad: number): string {
  const ring = points.flatMap(p => ringLayout(p, pad, 12))
  const hull = convexHull(ring)
  return `${hull.map((p, i) => `${i === 0 ? 'M' : 'L'}${p.x.toFixed(2)} ${p.y.toFixed(2)}`).join('')}Z`
}
