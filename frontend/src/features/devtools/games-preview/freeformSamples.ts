import {
  type CellState,
  composeRings,
  type FreeformCell,
  type FreeformGroup,
  hexLayout,
} from '@/ui/sheet'

// ---------------------------------------------------------------------------
// Freeform sample boards for the sheet kit preview.
// ---------------------------------------------------------------------------

// --- Flower board (the owner's layout) ----------------------------------------

/**
 * The owner's 37-cell hex board, row by row. Each token lists the flowers a
 * cell belongs to; `*` marks a flower centre.
 */
export const FLOWER_ROWS: string[][] = [
  ['A', 'A', 'B', 'B'],
  ['A', 'A*', 'AB', 'B*', 'B'],
  ['C', 'AC', 'AD', 'BD', 'BE', 'E'],
  ['C', 'C*', 'CD', 'D*', 'DE', 'E*', 'E'],
  ['C', 'CF', 'DF', 'DG', 'EG', 'E'],
  ['F', 'F*', 'FG', 'G*', 'G'],
  ['F', 'F', 'G', 'G'],
]

export const FLOWER_IDS = ['A', 'B', 'C', 'D', 'E', 'F', 'G'] as const

const FLOWER_MARGIN = 1.25
export const FLOWER_CELL_SIZE = 0.78

/** Board geometry: unit spacing between neighbouring cell centres. */
const HEX = hexLayout(3, 1)
export const FLOWER_WIDTH = Math.max(...HEX.map(c => c.x)) + FLOWER_MARGIN * 2
export const FLOWER_HEIGHT = Math.max(...HEX.map(c => c.y)) + FLOWER_MARGIN * 2

export interface FlowerCellBase {
  id: string
  x: number
  y: number
  hex: { q: number; r: number }
  position: string
  groups: string[]
  centerOf?: string
}

/** The board's cells with their flowers, built straight from FLOWER_ROWS. */
export const FLOWER_CELLS: FlowerCellBase[] = HEX.map(h => {
  const token = FLOWER_ROWS[h.row][h.index]
  const centerOf = token.endsWith('*') ? token[0] : undefined
  return {
    id: `r${h.row + 1}c${h.index + 1}`,
    x: h.x + FLOWER_MARGIN,
    y: h.y + FLOWER_MARGIN,
    hex: { q: h.q, r: h.r },
    position: `Row ${h.row + 1}, cell ${h.index + 1}`,
    groups: token.replaceAll('*', '').split(''),
    centerOf,
  }
})

export function flowerCells(states: Record<string, CellState>): FreeformCell[] {
  return FLOWER_CELLS.map(c => ({
    ...c,
    state: states[c.id] ?? 'empty',
    kind: 'check',
    tint: c.centerOf ? (c.centerOf === 'D' ? 'blue' : 'green') : undefined,
    printLabel: c.centerOf ? `Flower ${c.centerOf} center` : undefined,
    // Centres carry their flower's letter, so the middle flower is named too.
    print: c.centerOf,
  }))
}

export function flowerGroups(complete: Set<string>): FreeformGroup[] {
  return FLOWER_IDS.map(id => ({
    id,
    name: id,
    outline: { type: 'circle' },
    // The middle flower has no outward side; its centre cell shows the letter.
    labelPosition: id === 'D' ? 'none' : 'outward',
    complete: complete.has(id),
  }))
}

// --- Rings board (original) ---------------------------------------------------

/**
 * Five rings in two rows, like interlocking rings: six cells per ring at
 * 60 degree steps plus a centre. Top rings sit 3 apart and each bottom ring
 * sits between two of them, so every crossing lands on a cell of both rings.
 */
const R = 1
const RING_MARGIN = 1.1
export const RING_CELL_SIZE = 0.6
const H = R * Math.sqrt(3) * 0.5

const RING_SPECS = [
  { id: '1', center: { x: 0, y: 0 } },
  { id: '2', center: { x: 3 * R, y: 0 } },
  { id: '3', center: { x: 6 * R, y: 0 } },
  { id: '4', center: { x: 1.5 * R, y: H } },
  { id: '5', center: { x: 4.5 * R, y: H } },
].map(r => ({ ...r, radius: R, count: 6, startAngle: 0, withCenter: true }))

const RAW_RINGS = composeRings(RING_SPECS)
const minX = Math.min(...RAW_RINGS.map(c => c.x))
const minY = Math.min(...RAW_RINGS.map(c => c.y))
export const RING_WIDTH = Math.max(...RAW_RINGS.map(c => c.x)) - minX + RING_MARGIN * 2
export const RING_HEIGHT = Math.max(...RAW_RINGS.map(c => c.y)) - minY + RING_MARGIN * 2 + 0.4

export const RING_CELLS_BASE = [...RAW_RINGS]
  .map(c => ({ ...c, x: c.x - minX + RING_MARGIN, y: c.y - minY + RING_MARGIN }))
  .sort((a, b) => a.y - b.y || a.x - b.x)
  .map((c, i) => ({ ...c, id: `k${i + 1}`, position: `Cell ${i + 1}` }))

export const RING_IDS = RING_SPECS.map(r => r.id)

export function ringCells(states: Record<string, CellState>): FreeformCell[] {
  return RING_CELLS_BASE.map(c => ({
    id: c.id,
    x: c.x,
    y: c.y,
    position: c.position,
    groups: c.groups,
    state: states[c.id] ?? 'empty',
    kind: 'circle',
    printLabel: c.centerOf ? `Ring ${c.centerOf} center` : undefined,
    print: c.centerOf ? '·' : undefined,
  }))
}

export function ringGroups(complete: Set<string>): FreeformGroup[] {
  return RING_SPECS.map(r => ({
    id: r.id,
    name: r.id,
    outline: {
      type: 'circle',
      cx: r.center.x - minX + RING_MARGIN,
      cy: r.center.y - minY + RING_MARGIN,
      r: R + RING_CELL_SIZE * 0.62,
    },
    labelPosition: r.center.y > 0 ? 'below' : 'above',
    complete: complete.has(r.id),
  }))
}
