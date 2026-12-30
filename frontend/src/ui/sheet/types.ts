import type { ReactNode } from 'react'

/** Every state a sheet cell can be in. Legality ("available") always comes from props. */
export type CellState =
  'empty' | 'available' | 'pending' | 'marked' | 'crossed' | 'bonus' | 'locked'

/** What a cell holds when marked: a check, a circle, a written number, or a tally tick. */
export type CellKind = 'check' | 'circle' | 'number' | 'tally'

export interface SheetCell {
  id: string
  row: number
  col: number
  state: CellState
  kind?: CellKind
  /** Written value for number cells (shown when pending or marked). */
  value?: number | string
  /** Region id for irregular sheets. */
  region?: string
  /** Pre-printed content: an icon or small label shown under any mark. */
  print?: ReactNode
  /** Accessible description of the printed content (for example "carrot"). */
  printLabel?: string
}

export interface SheetRegion {
  id: string
  name: string
  /** One of four region tones; regions also get a hatch so tone is not the only cue. */
  tone: 'a' | 'b' | 'c' | 'd'
  complete?: boolean
}

export interface SheetGridProps {
  label: string
  rows: number
  cols: number
  cells: SheetCell[]
  regions?: SheetRegion[]
  /** Read-only: no focus, no callbacks (opponent thumbnails, end of game). */
  readOnly?: boolean
  /** Enter/Space/click on an available or pending cell. */
  onActivate?: (cell: SheetCell) => void
  /** Backspace/Delete on a pending cell. */
  onErase?: (cell: SheetCell) => void
  size?: 'sm' | 'md'
}

export interface TrackMilestone {
  at: number
  label: string
}

export interface TrackProps {
  label: string
  length: number
  /** Boxes already confirmed. */
  filled: number
  /** Boxes marked this round, after the filled ones. */
  pending?: number
  /** The next box may be marked this round. */
  available?: boolean
  /** Fill style: tracks of resources are checked, damage tracks crossed. */
  kind?: 'check' | 'cross'
  milestones?: TrackMilestone[]
  readOnly?: boolean
  onActivate?: () => void
  onErase?: () => void
}

export type NodeState = 'locked' | 'open' | 'available' | 'visited' | 'current' | 'pending'
export type PathState = 'locked' | 'open' | 'available' | 'pending' | 'marked'

export interface MapNode {
  id: string
  x: number
  y: number
  label: string
  state: NodeState
  icon?: ReactNode
  /** Where the label sits; move it on crowded maps. */
  labelPosition?: 'below' | 'above' | 'left' | 'right'
}

export interface MapPath {
  id: string
  from: string
  to: string
  state: PathState
}

export interface NodeMapProps {
  label: string
  /** Coordinates are in a 0..100 x 0..(height) box. */
  height?: number
  nodes: MapNode[]
  paths: MapPath[]
  readOnly?: boolean
  onActivate?: (node: MapNode) => void
  onErase?: (node: MapNode) => void
}

export interface SheetPlayer {
  id: string
  name: string
  ready: boolean
}

export interface ScoreRow {
  id: string
  label: string
  /** Points per player id. */
  points: Record<string, number>
}

// ---------------------------------------------------------------------------
// Freeform sheets: cells at explicit positions, overlapping groups.
// ---------------------------------------------------------------------------

/** Preprinted swatches. Each pairs its colour with a ring style and glyph. */
export type CellTint = 'blue' | 'green'

export interface FreeformCell extends Omit<SheetCell, 'row' | 'col' | 'region'> {
  /** Centre position in the sheet's coordinate space. */
  x: number
  y: number
  /** Accessible position, for example "Row 3, cell 2". */
  position: string
  /** Groups the cell belongs to; a cell may sit in several. */
  groups?: string[]
  tint?: CellTint
  /** Axial coordinates on hex boards, enabling the six hex directions. */
  hex?: { q: number; r: number }
}

export type GroupOutline =
  { type: 'circle'; cx?: number; cy?: number; r?: number } | { type: 'hull' } | { type: 'none' }

export interface FreeformGroup {
  id: string
  /** Short name used in accessible names, for example "A". */
  name: string
  outline?: GroupOutline
  /**
   * Where the group's name sits on its outline. 'outward' (default) places
   * it on the side facing away from the middle of the sheet.
   */
  labelPosition?: 'outward' | 'above' | 'below' | 'none'
  complete?: boolean
}

export interface FreeformSheetProps {
  label: string
  cells: FreeformCell[]
  groups?: FreeformGroup[]
  /** Size of the coordinate space the cell positions use. */
  width: number
  height: number
  /** Cell diameter in coordinate units. */
  cellSize: number
  /** Singular and plural nouns for groups in accessible names. */
  groupNoun?: [string, string]
  /** Decorative SVG drawn under the cells, in the same coordinate space. */
  background?: ReactNode
  readOnly?: boolean
  onActivate?: (cell: FreeformCell) => void
  onErase?: (cell: FreeformCell) => void
}

// ---------------------------------------------------------------------------
// Connected maps: rectangular rooms of any size joined by declared neighbours.
// ---------------------------------------------------------------------------

export type MapCellVariant = 'plain' | 'shaded' | 'blue' | 'green' | 'treasure' | 'highlight'

/** A dice condition shown instead of a value, for example "die = die" or "sum >= 9". */
export type DiceCondition =
  | { kind: 'pair'; relation: '=' | '<' | '>' }
  | { kind: 'sum'; relation: '=' | '>=' | '<='; target: number }
  | { kind: 'single'; relation: '=' | '>=' | '<='; target: number }

export interface MapIcon {
  icon: ReactNode
  /** Accessible name, for example "gem". */
  label: string
}

interface MapNodeBase {
  id: string
  /** Accessible position or name, for example "Cell 2b". */
  name: string
  /** Kind of space, for example "room"; part of the accessible name. */
  type?: string
  /** Top-left corner and size in the map's coordinate space. */
  x: number
  y: number
  w: number
  h: number
  /** Declared connections. Touching rooms are not connected unless listed. */
  neighbors: string[]
  state: CellState
}

export interface MapRoom extends MapNodeBase {
  kind: 'room'
  value?: number | string
  condition?: DiceCondition
  variant?: MapCellVariant
  reward?: MapIcon
  action?: MapIcon & { dice?: number }
}

export interface MapBlock extends MapNodeBase {
  kind: 'block'
  /** Larger creatures render as a large block. */
  size?: 'regular' | 'large'
  illustration?: ReactNode
  /** Values that may be written against this block. */
  accepts: (number | string)[]
  health: number
  /** Health boxes already marked. */
  marked: number
  /** Boxes marked this round. */
  pending?: number
  columns?: 1 | 2
  reward?: string
}

export type MapSpace = MapRoom | MapBlock

export interface MapSheetProps {
  label: string
  spaces: MapSpace[]
  width: number
  height: number
  /** Where Tab order starts walking the connections. */
  startId?: string
  readOnly?: boolean
  onActivate?: (space: MapSpace) => void
  onErase?: (space: MapSpace) => void
}
