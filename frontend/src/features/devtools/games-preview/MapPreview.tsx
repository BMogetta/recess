import { useState } from 'react'
import {
  type CellState,
  connectedIds,
  type MapBlock,
  type MapRoom,
  MapSheet,
  type MapSpace,
  mapEdges,
  RoundBar,
} from '@/ui/sheet'
import { testId } from '@/utils/testId'
import styles from './SheetPreview.module.css'

// ---------------------------------------------------------------------------
// Original placeholder icons and an original sample map for the preview.
// ---------------------------------------------------------------------------

const stroke = {
  fill: 'none',
  stroke: 'currentColor',
  strokeWidth: 1.8,
  strokeLinecap: 'round',
  strokeLinejoin: 'round',
} as const

const ICONS = {
  gem: (
    <svg viewBox='0 0 20 20' aria-hidden='true'>
      <path {...stroke} d='M4 8l3-4h6l3 4-6 8z M4 8h12 M8 4l2 4 2-4' />
    </svg>
  ),
  chest: (
    <svg viewBox='0 0 20 20' aria-hidden='true'>
      <path {...stroke} d='M3 9h14v7H3z M3 9a7 4 0 0 1 14 0 M10 11v2' />
    </svg>
  ),
  key: (
    <svg viewBox='0 0 20 20' aria-hidden='true'>
      <circle {...stroke} cx='6' cy='10' r='3' />
      <path {...stroke} d='M9 10h8 M14 10v3 M16 10v2' />
    </svg>
  ),
  lantern: (
    <svg viewBox='0 0 20 20' aria-hidden='true'>
      <path {...stroke} d='M7 6h6l1 9H6z M8 6V4h4v2 M10 9v3' />
    </svg>
  ),
  rune: (
    <svg viewBox='0 0 20 20' aria-hidden='true'>
      <path {...stroke} d='M10 3v14 M10 7l4-3 M10 11l-4 3' />
    </svg>
  ),
}

/** A spiny bramble creature, drawn for this preview. */
const BRAMBLE = (
  <svg viewBox='0 0 40 40' aria-hidden='true'>
    <path {...stroke} d='M8 28c2-10 22-10 24 0 M12 22l-3-5 M18 19l-1-6 M24 19l2-6 M29 22l4-4' />
    <circle cx='16' cy='25' r='1.5' fill='currentColor' />
    <circle cx='24' cy='25' r='1.5' fill='currentColor' />
  </svg>
)

/** A tall hollow guardian, drawn for this preview. */
const WARDEN = (
  <svg viewBox='0 0 40 40' aria-hidden='true'>
    <path {...stroke} d='M12 36V16a8 8 0 0 1 16 0v20 M8 24l4-2 M32 24l-4-2 M15 36v-6 M25 36v-6' />
    <path {...stroke} d='M16 17h2 M22 17h2' />
    <path {...stroke} d='M17 23q3 2 6 0' />
  </svg>
)

type Base = Omit<MapRoom, 'state' | 'kind'>

const ROOMS: Base[] = [
  {
    id: '1a',
    name: 'Cell 1a',
    type: 'room',
    x: 0,
    y: 0,
    w: 4,
    h: 3,
    neighbors: ['1b', '2a'],
    value: 3,
  },
  {
    id: '1b',
    name: 'Cell 1b',
    type: 'room',
    x: 4,
    y: 0,
    w: 3,
    h: 3,
    neighbors: ['1c'],
    value: 5,
    variant: 'shaded',
  },
  {
    id: '1c',
    name: 'Cell 1c',
    type: 'hall',
    x: 7,
    y: 0,
    w: 5,
    h: 2,
    neighbors: ['2c', '3d'],
    condition: { kind: 'pair', relation: '=' },
    variant: 'blue',
  },
  {
    id: '2a',
    name: 'Cell 2a',
    type: 'room',
    x: 0,
    y: 3,
    w: 3,
    h: 4,
    neighbors: ['2b', '3a'],
    value: 2,
    reward: { icon: ICONS.gem, label: 'gem' },
  },
  {
    id: '2b',
    name: 'Cell 2b',
    type: 'room',
    x: 3,
    y: 3,
    w: 4,
    h: 2,
    neighbors: ['3b'],
    value: 7,
    reward: { icon: ICONS.gem, label: 'gem' },
  },
  {
    id: '2c',
    name: 'Cell 2c',
    type: 'vault',
    x: 7,
    y: 2,
    w: 3,
    h: 3,
    neighbors: ['gnasher', '3c'],
    value: 9,
    variant: 'treasure',
    reward: { icon: ICONS.chest, label: 'chest' },
  },
  {
    id: '3a',
    name: 'Cell 3a',
    type: 'room',
    x: 0,
    y: 7,
    w: 4,
    h: 2,
    neighbors: ['4a'],
    value: 6,
    variant: 'green',
  },
  {
    id: '3b',
    name: 'Cell 3b',
    type: 'room',
    x: 4,
    y: 5,
    w: 3,
    h: 4,
    neighbors: ['3c', '4b'],
    condition: { kind: 'sum', relation: '>=', target: 9 },
  },
  {
    id: '3c',
    name: 'Cell 3c',
    type: 'room',
    x: 7,
    y: 5,
    w: 3,
    h: 2,
    neighbors: ['4c'],
    value: 1,
    action: { icon: ICONS.key, label: 'key', dice: 1 },
  },
  {
    id: '3d',
    name: 'Cell 3d',
    type: 'tower',
    x: 14,
    y: 0,
    w: 4,
    h: 3,
    neighbors: ['4d'],
    value: 8,
    action: { icon: ICONS.lantern, label: 'lantern', dice: 2 },
  },
  { id: '4a', name: 'Cell 4a', type: 'room', x: 0, y: 9, w: 5, h: 3, neighbors: ['4b'], value: 4 },
  {
    id: '4b',
    name: 'Cell 4b',
    type: 'shrine',
    x: 5,
    y: 9,
    w: 3,
    h: 3,
    neighbors: ['4c'],
    value: 10,
    variant: 'highlight',
    reward: { icon: ICONS.rune, label: 'rune' },
  },
  {
    id: '4c',
    name: 'Cell 4c',
    type: 'room',
    x: 8,
    y: 7,
    w: 4,
    h: 3,
    neighbors: ['warden'],
    condition: { kind: 'pair', relation: '<' },
    variant: 'shaded',
  },
  {
    id: '4d',
    name: 'Cell 4d',
    type: 'room',
    x: 14,
    y: 3,
    w: 4,
    h: 4,
    neighbors: ['warden', 'gnasher'],
    value: 12,
    reward: { icon: ICONS.gem, label: 'gem' },
  },
]

type BlockBase = Omit<MapBlock, 'state' | 'kind' | 'marked' | 'pending'>

const BLOCKS: BlockBase[] = [
  {
    id: 'gnasher',
    name: 'Bramble Gnasher',
    type: 'creature',
    x: 10,
    y: 2,
    w: 4,
    h: 5,
    neighbors: ['4d'],
    illustration: BRAMBLE,
    accepts: [4, 5],
    health: 4,
    columns: 2,
    reward: '+2 gems',
  },
  {
    id: 'warden',
    name: 'Hollow Warden',
    type: 'large creature',
    size: 'large',
    x: 12,
    y: 7,
    w: 6,
    h: 5,
    neighbors: [],
    illustration: WARDEN,
    accepts: [10, 11, 12],
    health: 8,
    columns: 2,
    reward: 'Map key',
  },
]

export const MAP_WIDTH = 18
export const MAP_HEIGHT = 12

interface MapState {
  marked: Set<string>
  crossed: Set<string>
  health: Record<string, number>
  pendingRoom: string | null
  pendingHit: string | null
}

function initial(): MapState {
  return {
    marked: new Set(['1a', '2a']),
    crossed: new Set(['3a']),
    health: { gnasher: 1, warden: 0 },
    pendingRoom: null,
    pendingHit: null,
  }
}

/** Builds the map spaces from state. Preview rule: spaces next to a marked one are available. */
export function mapSpaces(state: MapState): MapSpace[] {
  const all: Pick<MapSpace, 'id' | 'neighbors'>[] = [...ROOMS, ...BLOCKS]
  const edges = mapEdges(all)
  const reached = new Set([...state.marked].flatMap(id => connectedIds(id, edges)))
  const busy = state.pendingRoom !== null || state.pendingHit !== null
  const rooms: MapSpace[] = ROOMS.map(r => {
    let s: CellState = 'empty'
    if (state.marked.has(r.id)) s = 'marked'
    else if (state.crossed.has(r.id)) s = 'crossed'
    else if (state.pendingRoom === r.id) s = 'pending'
    else if (!busy && reached.has(r.id)) s = 'available'
    else if (r.id === '3d') s = 'locked'
    return { ...r, kind: 'room', state: s }
  })
  const blocks: MapSpace[] = BLOCKS.map(b => {
    const marked = state.health[b.id] ?? 0
    const pending = state.pendingHit === b.id ? 1 : 0
    let s: CellState = marked >= b.health ? 'marked' : 'empty'
    if (pending) s = 'pending'
    else if (!busy && s !== 'marked' && (reached.has(b.id) || marked > 0)) s = 'available'
    return { ...b, kind: 'block', marked, pending, state: s }
  })
  return [...rooms, ...blocks]
}

/** Map sample in the sheet kit preview: every room variant, two blocks, openings and a bridge. */
export function MapPreview() {
  const [state, setState] = useState<MapState>(initial)
  const spaces = mapSpaces(state)

  function activate(space: MapSpace) {
    if (space.kind === 'block') {
      setState(s => ({ ...s, pendingHit: s.pendingHit === space.id ? null : space.id }))
    } else {
      setState(s => ({ ...s, pendingRoom: s.pendingRoom === space.id ? null : space.id }))
    }
  }

  function confirm() {
    setState(s => {
      const marked = new Set(s.marked)
      if (s.pendingRoom) marked.add(s.pendingRoom)
      const health = { ...s.health }
      if (s.pendingHit) health[s.pendingHit] = (health[s.pendingHit] ?? 0) + 1
      return { ...s, marked, health, pendingRoom: null, pendingHit: null }
    })
  }

  const pending = (state.pendingRoom ? 1 : 0) + (state.pendingHit ? 1 : 0)

  return (
    <div className={styles.sample} {...testId('map-preview')}>
      <div className={styles.sheetArea}>
        <MapSheet
          label='Ruin map'
          spaces={spaces}
          width={MAP_WIDTH}
          height={MAP_HEIGHT}
          startId='1a'
          onActivate={activate}
          onErase={() => setState(s => ({ ...s, pendingRoom: null, pendingHit: null }))}
        />
      </div>
      <p className={styles.hint}>
        Preview rule only: any space connected to a marked one is available; creatures take one hit
        per round. The dotted line from 1c to 3d is a bridge between spaces that do not touch.
      </p>
      <div className={styles.stickyBar}>
        <RoundBar
          dice={[
            { id: 'a', kind: 'die', sides: 6, value: 4 },
            { id: 'b', kind: 'die', sides: 6, value: 6 },
          ]}
          status={<span>Expedition · turn 3</span>}
          players={[{ id: 'p-you', name: 'you', ready: false }]}
          localPlayerId='p-you'
          pendingCount={pending}
          canConfirm={pending > 0}
          onUndo={() => setState(s => ({ ...s, pendingRoom: null, pendingHit: null }))}
          onConfirm={confirm}
        />
      </div>
    </div>
  )
}
