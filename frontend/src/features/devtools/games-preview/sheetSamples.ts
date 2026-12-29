import type { MapNode, MapPath, SheetCell, SheetRegion } from '@/ui/sheet'

// ---------------------------------------------------------------------------
// Two original sample sheets for the sheet kit preview. They are made up for
// this preview and only carry enough "rules" to exercise every kit state.
// ---------------------------------------------------------------------------

// --- Allotment: a 6x6 garden plot -------------------------------------------

/** H herb bed, R root patch, F flower border, P pond edge, S stepping stones. */
const PLOT = ['HHHRRR', 'HHHRRR', 'FFSSRR', 'FFSSPP', 'FFSSPP', 'FFFPPP']

export const GARDEN_REGIONS: SheetRegion[] = [
  { id: 'H', name: 'Herb bed', tone: 'a' },
  { id: 'R', name: 'Root patch', tone: 'b' },
  { id: 'F', name: 'Flower border', tone: 'c' },
  { id: 'P', name: 'Pond edge', tone: 'd' },
]

const PRINT: Record<string, { glyph: string; label: string }> = {
  H: { glyph: '❦', label: 'herb' },
  R: { glyph: '◒', label: 'root' },
  F: { glyph: '✿', label: 'flower' },
  P: { glyph: '≈', label: 'reed' },
  S: { glyph: '◇', label: 'stepping stone' },
}

export interface GardenState {
  /** Confirmed marks per cell id. */
  marked: Set<string>
  crossed: Set<string>
  bonus: Set<string>
  harvest: (number | null)[]
  water: number
  /** This round's single action. */
  pending:
    | { type: 'plant'; cell: string }
    | { type: 'harvest'; index: number }
    | { type: 'water' }
    | null
}

export function initialGarden(): GardenState {
  return {
    marked: new Set(['0:0', '0:1', '1:0', '0:3', '1:4', '3:0', '4:4', '5:5']),
    crossed: new Set(['2:5', '5:0']),
    bonus: new Set(['1:1']),
    harvest: [7, null, null, null],
    water: 3,
    pending: null,
  }
}

/**
 * Plant rule for the preview: the first die picks a row, the second a
 * column; any empty bed in that row or column may be planted.
 */
export function gardenCells(
  state: GardenState,
  dice: [number, number] | null,
  readOnly = false,
): SheetCell[] {
  const cells: SheetCell[] = []
  PLOT.forEach((line, row) => {
    ;[...line].forEach((regionId, col) => {
      const id = `${row}:${col}`
      const print = PRINT[regionId]
      let cellState: SheetCell['state'] = 'empty'
      if (regionId === 'S') cellState = 'locked'
      else if (state.bonus.has(id)) cellState = 'bonus'
      else if (state.crossed.has(id)) cellState = 'crossed'
      else if (state.marked.has(id)) cellState = 'marked'
      else if (state.pending?.type === 'plant' && state.pending.cell === id) cellState = 'pending'
      else if (
        !readOnly &&
        !state.pending &&
        dice &&
        (row === dice[0] - 1 || col === dice[1] - 1)
      ) {
        cellState = 'available'
      }
      cells.push({
        id,
        row,
        col,
        region: regionId === 'S' ? undefined : regionId,
        state: cellState,
        kind: regionId === 'F' ? 'circle' : 'check',
        print: print.glyph,
        printLabel: print.label,
      })
    })
  })
  return cells
}

export function gardenRegions(state: GardenState): SheetRegion[] {
  return GARDEN_REGIONS.map(r => ({ ...r, complete: regionComplete(state, r.id) }))
}

export function regionComplete(state: GardenState, regionId: string): boolean {
  const ids: string[] = []
  PLOT.forEach((line, row) => {
    ;[...line].forEach((ch, col) => {
      if (ch === regionId) ids.push(`${row}:${col}`)
    })
  })
  return ids.every(id => state.marked.has(id) || state.bonus.has(id) || state.crossed.has(id))
}

export function harvestCells(
  state: GardenState,
  dice: [number, number] | null,
  readOnly = false,
): SheetCell[] {
  const nextFree = state.harvest.indexOf(null)
  return state.harvest.map((v, i) => {
    const pendingHere = state.pending?.type === 'harvest' && state.pending.index === i
    let cellState: SheetCell['state'] = v === null ? 'empty' : 'marked'
    if (pendingHere) cellState = 'pending'
    else if (!readOnly && v === null && i === nextFree && dice && !state.pending)
      cellState = 'available'
    return {
      id: `harvest-${i}`,
      row: 0,
      col: i,
      kind: 'number',
      state: cellState,
      value: pendingHere && dice ? dice[0] + dice[1] : (v ?? undefined),
      printLabel: `harvest ${i + 1}`,
    }
  })
}

export const GARDEN_ROWS = PLOT.length
export const GARDEN_COLS = PLOT[0].length

// --- Lantern cave: a small crawl map ------------------------------------------

const CAVE_NODES: Omit<MapNode, 'state'>[] = [
  { id: 'mouth', x: 8, y: 34, label: 'Cave mouth', icon: '⌂', labelPosition: 'above' },
  { id: 'drip', x: 26, y: 14, label: 'Drip hall', icon: '∴', labelPosition: 'left' },
  { id: 'moss', x: 28, y: 52, label: 'Moss steps', icon: '≋' },
  { id: 'echo', x: 48, y: 30, label: 'Echo room', icon: '◎' },
  { id: 'roots', x: 46, y: 60, label: 'Root tunnel', icon: '⌇' },
  { id: 'crystal', x: 66, y: 12, label: 'Crystal nook', icon: '◆', labelPosition: 'right' },
  { id: 'pool', x: 68, y: 46, label: 'Still pool', icon: '◡' },
  { id: 'bones', x: 84, y: 28, label: 'Old camp', icon: '✕', labelPosition: 'above' },
  { id: 'vault', x: 90, y: 58, label: 'Sealed vault', icon: '⚿' },
]

const CAVE_EDGES: [string, string][] = [
  ['mouth', 'drip'],
  ['mouth', 'moss'],
  ['drip', 'echo'],
  ['moss', 'echo'],
  ['moss', 'roots'],
  ['echo', 'crystal'],
  ['echo', 'pool'],
  ['roots', 'pool'],
  ['crystal', 'bones'],
  ['pool', 'bones'],
  ['pool', 'vault'],
]

export interface CaveState {
  current: string
  visited: string[]
  /** Paths walked, as "a|b" keys. */
  walked: Set<string>
  health: number
  loot: number
  gold: (number | null)[]
  hasKey: boolean
  pending: { type: 'move'; to: string } | { type: 'loot' } | { type: 'gold'; index: number } | null
  /** Damage marked this round with the move. */
  pendingDamage: number
}

export function initialCave(): CaveState {
  return {
    current: 'echo',
    visited: ['mouth', 'moss'],
    walked: new Set(['mouth|moss', 'moss|echo']),
    health: 2,
    loot: 2,
    gold: [4, null, null],
    hasKey: false,
    pending: null,
    pendingDamage: 0,
  }
}

const edgeKey = (a: string, b: string) => [a, b].sort().join('|')

export function caveNeighbours(state: CaveState): string[] {
  return CAVE_EDGES.filter(([a, b]) => a === state.current || b === state.current).map(([a, b]) =>
    a === state.current ? b : a,
  )
}

export function caveMap(
  state: CaveState,
  rolled: boolean,
  readOnly = false,
): { nodes: MapNode[]; paths: MapPath[] } {
  const neighbours = new Set(caveNeighbours(state))
  const pendingTo = state.pending?.type === 'move' ? state.pending.to : null
  const nodes = CAVE_NODES.map(n => {
    let s: MapNode['state'] = 'open'
    if (n.id === 'vault' && !state.hasKey) s = 'locked'
    else if (n.id === state.current) s = 'current'
    else if (n.id === pendingTo) s = 'pending'
    else if (state.visited.includes(n.id)) s = 'visited'
    else if (!readOnly && rolled && !state.pending && neighbours.has(n.id)) s = 'available'
    return { ...n, state: s }
  })
  const paths = CAVE_EDGES.map(([a, b]) => {
    const key = edgeKey(a, b)
    let s: MapPath['state'] = 'open'
    if ((a === 'vault' || b === 'vault') && !state.hasKey) s = 'locked'
    if (state.walked.has(key)) s = 'marked'
    else if (pendingTo && key === edgeKey(state.current, pendingTo)) s = 'pending'
    else if (
      !readOnly &&
      rolled &&
      !state.pending &&
      (a === state.current || b === state.current) &&
      s !== 'locked'
    ) {
      s = 'available'
    }
    return { id: key, from: a, to: b, state: s }
  })
  return { nodes, paths }
}

export function lootCells(state: CaveState, rolled: boolean): SheetCell[] {
  return Array.from({ length: 6 }, (_, i) => {
    let s: SheetCell['state'] = i < state.loot ? 'marked' : 'empty'
    if (state.pending?.type === 'loot' && i === state.loot) s = 'pending'
    else if (rolled && !state.pending && i === state.loot) s = 'available'
    if (i === 5 && s === 'empty') s = 'bonus'
    return {
      id: `loot-${i}`,
      row: 0,
      col: i,
      kind: 'tally',
      state: s,
      printLabel: i === 5 ? 'key' : `loot ${i + 1}`,
    }
  })
}

export function goldCells(state: CaveState, sum: number | null): SheetCell[] {
  const nextFree = state.gold.indexOf(null)
  return state.gold.map((v, i) => {
    const pendingHere = state.pending?.type === 'gold' && state.pending.index === i
    let s: SheetCell['state'] = v === null ? 'empty' : 'marked'
    if (pendingHere) s = 'pending'
    else if (v === null && i === nextFree && sum !== null && !state.pending) s = 'available'
    return {
      id: `gold-${i}`,
      row: 0,
      col: i,
      kind: 'number',
      state: s,
      value: pendingHere ? (sum ?? undefined) : (v ?? undefined),
      printLabel: `gold ${i + 1}`,
    }
  })
}

export { edgeKey }
