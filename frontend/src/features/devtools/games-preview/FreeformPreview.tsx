import { useEffect, useRef, useState } from 'react'
import type { DieSides } from '@/ui/dice'
import {
  type Bonus,
  BonusCallout,
  type CellState,
  type FreeformCell,
  type FreeformGroup,
  FreeformSheet,
  groupComplete,
  newlyCompleted,
  RoundBar,
} from '@/ui/sheet'
import { testId } from '@/utils/testId'
import {
  FLOWER_CELL_SIZE,
  FLOWER_HEIGHT,
  FLOWER_IDS,
  FLOWER_WIDTH,
  flowerCells,
  flowerGroups,
  RING_CELL_SIZE,
  RING_HEIGHT,
  RING_IDS,
  RING_WIDTH,
  ringCells,
  ringGroups,
} from './freeformSamples'
import styles from './SheetPreview.module.css'

const PLAYERS = [
  { id: 'p-you', name: 'you', ready: false },
  { id: 'p-ada', name: 'ada', ready: true },
]

interface BoardDef {
  label: string
  noun: [string, string]
  /** Toy rule: the die picks a group; the top face means any group. */
  sides: DieSides
  groupIds: readonly string[]
  width: number
  height: number
  cellSize: number
  cells: (states: Record<string, CellState>) => FreeformCell[]
  groups: (complete: Set<string>) => FreeformGroup[]
  hint: string
}

const BOARDS: Record<'flowers' | 'rings', BoardDef> = {
  flowers: {
    label: 'Flower board',
    noun: ['flower', 'flowers'],
    sides: 8,
    groupIds: FLOWER_IDS,
    width: FLOWER_WIDTH,
    height: FLOWER_HEIGHT,
    cellSize: FLOWER_CELL_SIZE,
    cells: flowerCells,
    groups: flowerGroups,
    hint: 'Preview rule only: the d8 picks flower A to G (8 means any); mark one empty cell of that flower.',
  },
  rings: {
    label: 'Rings board',
    noun: ['ring', 'rings'],
    sides: 6,
    groupIds: RING_IDS,
    width: RING_WIDTH,
    height: RING_HEIGHT,
    cellSize: RING_CELL_SIZE,
    cells: ringCells,
    groups: ringGroups,
    hint: 'Preview rule only: the d6 picks ring 1 to 5 (6 means any); mark one empty cell of that ring.',
  },
}

const INITIAL: Record<'flowers' | 'rings', Record<string, CellState>> = {
  // Flower A one mark short of complete, including its two shared cells.
  flowers: {
    r1c1: 'marked',
    r1c2: 'marked',
    r2c1: 'marked',
    r2c2: 'marked',
    r2c3: 'marked',
    r3c2: 'marked',
    r4c4: 'marked',
    r5c3: 'crossed',
  },
  rings: { k1: 'marked', k4: 'marked', k5: 'marked' },
}

/**
 * Freeform boards in the sheet kit preview: the owner's flower board and an
 * original rings board, with a toy roll-and-mark rule.
 */
export function FreeformPreview({
  board,
  latency,
}: {
  board: 'flowers' | 'rings'
  latency: number
}) {
  const def = BOARDS[board]
  const [states, setStates] = useState<Record<string, CellState>>(INITIAL[board])
  const [pending, setPending] = useState<string | null>(null)
  const [die, setDie] = useState<number | null>(() => 1 + Math.floor(Math.random() * def.sides))
  const [rollKey, setRollKey] = useState(0)
  const [bonus, setBonus] = useState<Bonus | null>(null)
  const timer = useRef<number | undefined>(undefined)
  useEffect(() => () => window.clearTimeout(timer.current), [])

  const confirmedCells = def.cells(states)
  const complete = new Set(def.groupIds.filter(g => groupComplete(g, confirmedCells)))
  const chosen = die === null ? null : die > def.groupIds.length ? 'any' : def.groupIds[die - 1]

  const cells = confirmedCells.map(c => {
    if (c.id === pending) return { ...c, state: 'pending' as const }
    if (
      !pending &&
      chosen &&
      c.state === 'empty' &&
      (chosen === 'any' || c.groups?.includes(chosen))
    ) {
      return { ...c, state: 'available' as const }
    }
    return c
  })

  function roll() {
    window.clearTimeout(timer.current)
    setPending(null)
    setRollKey(k => k + 1)
    const next = 1 + Math.floor(Math.random() * def.sides)
    if (latency === 0) setDie(next)
    else {
      setDie(null)
      timer.current = window.setTimeout(() => setDie(next), latency)
    }
  }

  function confirm() {
    if (!pending) return
    const next = { ...states, [pending]: 'marked' as const }
    const done = newlyCompleted(def.groups(new Set()), def.cells(states), def.cells(next))
    setStates(next)
    setPending(null)
    if (done.length > 0) {
      const names = done.map(id => `${def.noun[0]} ${id}`).join(' and ')
      setBonus({
        id: `${Date.now()}`,
        title: `${names[0].toUpperCase()}${names.slice(1)} complete`,
        detail: '+5 points',
      })
    }
    roll()
  }

  return (
    <div className={styles.sample} {...testId(`freeform-preview-${board}`)}>
      <BonusCallout bonus={bonus} />
      <div className={styles.sheetArea}>
        <FreeformSheet
          label={def.label}
          cells={cells}
          groups={def.groups(complete)}
          width={def.width}
          height={def.height}
          cellSize={def.cellSize}
          groupNoun={def.noun}
          onActivate={c => setPending(c.state === 'pending' ? null : c.id)}
          onErase={() => setPending(null)}
        />
      </div>
      <p className={styles.hint}>{def.hint}</p>
      <div className={styles.stickyBar}>
        <RoundBar
          dice={[{ id: 'pick', kind: 'die', sides: def.sides, value: die }]}
          rollKey={rollKey}
          status={
            <span>
              {chosen === null
                ? 'Rolling'
                : chosen === 'any'
                  ? `Any ${def.noun[0]}`
                  : `${def.noun[0]} ${chosen}`}
            </span>
          }
          players={PLAYERS}
          localPlayerId='p-you'
          pendingCount={pending ? 1 : 0}
          canConfirm={pending !== null}
          onUndo={() => setPending(null)}
          onConfirm={confirm}
        />
      </div>
    </div>
  )
}
