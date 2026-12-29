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
