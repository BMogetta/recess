import { useEffect, useRef, useState } from 'react'
import type { TrayItem } from '@/ui/dice'
import {
  type Bonus,
  BonusCallout,
  NodeMap,
  type OpponentSheet,
  OpponentSheets,
  RoundBar,
  type ScoreRow,
  ScoreTable,
  SheetGrid,
  type SheetPlayer,
  Track,
} from '@/ui/sheet'
import { testId } from '@/utils/testId'
import { FreeformPreview } from './FreeformPreview'
import { Segmented } from './GamesPreview'
import { MapPreview } from './MapPreview'
import styles from './SheetPreview.module.css'
import {
  type CaveState,
  caveMap,
  caveNeighbours,
  edgeKey,
  GARDEN_COLS,
  GARDEN_ROWS,
  type GardenState,
  gardenCells,
  gardenRegions,
  goldCells,
  harvestCells,
  initialCave,
  initialGarden,
  lootCells,
  regionComplete,
} from './sheetSamples'

const SAMPLES = ['garden', 'cave', 'flowers', 'rings', 'map'] as const
type Sample = (typeof SAMPLES)[number]
const SAMPLE_LABELS: Record<Sample, string> = {
  garden: 'Allotment (grid)',
  cave: 'Lantern cave (map)',
  flowers: 'Flower board (hex)',
  rings: 'Rings (freeform)',
  map: 'Ruin map (connected)',
}
const LATENCIES = ['0', '500', '1500'] as const

const LOCAL = 'p-you'
const BASE_PLAYERS: SheetPlayer[] = [
  { id: LOCAL, name: 'you', ready: false },
  { id: 'p-ada', name: 'ada', ready: false },
  { id: 'p-lin', name: 'lin', ready: true },
  { id: 'p-kofi', name: 'kofi', ready: false },
]

const WATER_MILESTONES = [
  { at: 4, label: 'Sprinkler' },
  { at: 8, label: 'Rain barrel' },
]

const d6 = () => 1 + Math.floor(Math.random() * 6)

/** Shared roll with simulated server latency; values are decided here, as the server would. */
function useSharedRoll(latency: number, count: number) {
  const [values, setValues] = useState<number[] | null>(() => Array.from({ length: count }, d6))
  const [rollKey, setRollKey] = useState(0)
  const timer = useRef<number | undefined>(undefined)
  useEffect(() => () => window.clearTimeout(timer.current), [])
  function roll() {
    window.clearTimeout(timer.current)
    const next = Array.from({ length: count }, d6)
    setRollKey(k => k + 1)
    if (latency === 0) setValues(next)
    else {
      setValues(null)
      timer.current = window.setTimeout(() => setValues(next), latency)
    }
  }
  return { values, rollKey, roll }
}

/**
 * Sheet kit playground with two original sample sheets. The preview plays
 * the server: it rolls, decides which cells are legal and simulates the
 * other players.
 */
export function SheetPreview() {
  const [sample, setSample] = useState<Sample>('garden')
  const [latency, setLatency] = useState<(typeof LATENCIES)[number]>('500')
  return (
    <div className={styles.root} {...testId('sheet-preview')}>
      <div className={styles.controls}>
        <Segmented
          label='Sample sheet'
          options={SAMPLES}
          value={sample}
          getLabel={s => SAMPLE_LABELS[s]}
          onSelect={setSample}
          idPrefix='sheet-sample'
        />
        <Segmented
          label='Roll latency'
          options={LATENCIES}
          value={latency}
          getLabel={l => `${l} ms`}
          onSelect={setLatency}
          idPrefix='sheet-latency'
        />
      </div>
      {sample === 'garden' && <GardenSample latency={Number(latency)} />}
      {sample === 'cave' && <CaveSample latency={Number(latency)} />}
      {sample === 'map' && <MapPreview />}
      {(sample === 'flowers' || sample === 'rings') && (
        <FreeformPreview key={sample} board={sample} latency={Number(latency)} />
      )}
    </div>
  )
}

interface FlowControls {
  players: SheetPlayer[]
  setPlayers: (fn: (p: SheetPlayer[]) => SheetPlayer[]) => void
  bonus: Bonus | null
  setBonus: (b: Bonus | null) => void
  ended: boolean
  setEnded: (e: boolean) => void
}

function useFlow(): FlowControls {
  const [players, setPlayers] = useState(BASE_PLAYERS)
  const [bonus, setBonusState] = useState<Bonus | null>(null)
  const [ended, setEnded] = useState(false)
  const timer = useRef<number | undefined>(undefined)
  useEffect(() => () => window.clearTimeout(timer.current), [])
  function setBonus(b: Bonus | null) {
    window.clearTimeout(timer.current)
    setBonusState(b)
    if (b) timer.current = window.setTimeout(() => setBonusState(null), 3200)
  }
  return { players, setPlayers, bonus, setBonus, ended, setEnded }
}

function FlowButtons({
  flow,
  onNextRound,
  onTriggerBonus,
}: {
  flow: FlowControls
  onNextRound: () => void
  onTriggerBonus: () => void
}) {
  return (
    <div className={styles.flowButtons}>
      <button
        type='button'
        className='btn btn-ghost btn-sm'
        onClick={onNextRound}
        {...testId('sheet-next-round')}
      >
        Next round (roll)
      </button>
      <button
        type='button'
        className='btn btn-ghost btn-sm'
        onClick={() =>
          flow.setPlayers(ps => ps.map(p => (p.id === LOCAL ? p : { ...p, ready: true })))
        }
        {...testId('sheet-others-ready')}
      >
        Others get ready
      </button>
      <button
        type='button'
        className='btn btn-ghost btn-sm'
        onClick={onTriggerBonus}
        {...testId('sheet-trigger-bonus')}
      >
        Trigger bonus
      </button>
      <button
        type='button'
        className='btn btn-secondary btn-sm'
        onClick={() => flow.setEnded(!flow.ended)}
        aria-pressed={flow.ended}
        {...testId('sheet-end-game')}
      >
        {flow.ended ? 'Back to the sheet' : 'End of game'}
      </button>
    </div>
  )
}

function toTray(values: number[] | null, sides: (4 | 6)[]): TrayItem[] {
  return sides.map((s, i) => ({
    id: `die-${i}`,
    kind: 'die',
    sides: s,
    value: values ? values[i] : null,
  }))
}

// --- Allotment ----------------------------------------------------------------

const OPPONENT_GARDENS: Record<string, GardenState> = {
  'p-ada': {
    ...initialGarden(),
    marked: new Set(['0:0', '0:1', '0:2', '1:0', '1:2', '3:4', '4:5', '2:0', '3:1']),
    water: 6,
  },
  'p-lin': {
    ...initialGarden(),
    marked: new Set(['0:3', '0:4', '0:5', '1:3', '5:1', '5:2']),
    water: 2,
  },
  'p-kofi': { ...initialGarden(), marked: new Set(['2:1', '3:0', '4:0', '4:1']), water: 4 },
}

function GardenSheet({
  state,
  dice,
  readOnly,
  onState,
}: {
  state: GardenState
  dice: [number, number] | null
  readOnly?: boolean
  onState?: (next: GardenState) => void
}) {
  const set = (patch: Partial<GardenState>) => onState?.({ ...state, ...patch })
  return (
    <div className={styles.sheet}>
      <SheetGrid
        label='Garden plot'
        rows={GARDEN_ROWS}
        cols={GARDEN_COLS}
        cells={gardenCells(state, dice, readOnly)}
        regions={gardenRegions(state)}
        readOnly={readOnly}
        onActivate={cell =>
          set({ pending: cell.state === 'pending' ? null : { type: 'plant', cell: cell.id } })
        }
        onErase={() => set({ pending: null })}
      />
      <div className={styles.sheetSide}>
        <div>
          <p className={styles.sideLabel}>Harvest (write the dice total)</p>
          <SheetGrid
            label='Harvest boxes'
            rows={1}
            cols={4}
            cells={harvestCells(state, dice, readOnly)}
            readOnly={readOnly}
            onActivate={cell =>
              set({
                pending: cell.state === 'pending' ? null : { type: 'harvest', index: cell.col },
              })
            }
            onErase={() => set({ pending: null })}
          />
        </div>
        <Track
          label='Water'
          length={10}
          filled={state.water}
          pending={state.pending?.type === 'water' ? 1 : 0}
          available={!readOnly && !!dice && !state.pending}
          milestones={WATER_MILESTONES}
          readOnly={readOnly}
          onActivate={() => set({ pending: { type: 'water' } })}
          onErase={() => set({ pending: null })}
        />
      </div>
    </div>
  )
}

function GardenSample({ latency }: { latency: number }) {
  const flow = useFlow()
  const { values, rollKey, roll } = useSharedRoll(latency, 2)
  const [state, setState] = useState<GardenState>(initialGarden)
  const [confirmed, setConfirmed] = useState(false)
  const [secret, setSecret] = useState(false)
  const dice = values ? ([values[0], values[1]] as [number, number]) : null

  function confirm() {
    if (!state.pending || !dice) return
    const p = state.pending
    const next: GardenState = {
      ...state,
      marked: new Set(state.marked),
      harvest: [...state.harvest],
      pending: null,
    }
    if (p.type === 'plant') next.marked.add(p.cell)
    if (p.type === 'harvest') next.harvest[p.index] = dice[0] + dice[1]
    if (p.type === 'water') next.water = Math.min(10, state.water + 1)
    setState(next)
    setConfirmed(true)
    flow.setPlayers(ps => ps.map(pl => (pl.id === LOCAL ? { ...pl, ready: true } : pl)))
    const done = gardenRegions(next).find(r => r.complete && !regionComplete(state, r.id))
    const milestone = WATER_MILESTONES.find(m => next.water >= m.at && state.water < m.at)
    if (done)
      flow.setBonus({ id: `${Date.now()}`, title: `${done.name} complete`, detail: '+4 points' })
    else if (milestone)
      flow.setBonus({
        id: `${Date.now()}`,
        title: `${milestone.label} unlocked`,
        detail: 'Water twice next round',
      })
  }

  function nextRound() {
    setState(s => ({ ...s, pending: null }))
    setConfirmed(false)
    flow.setPlayers(ps => ps.map(p => ({ ...p, ready: p.id === 'p-lin' })))
    roll()
  }

  const opponents: OpponentSheet[] = BASE_PLAYERS.filter(p => p.id !== LOCAL).map(p => ({
    id: p.id,
    name: p.name,
    ready: flow.players.find(x => x.id === p.id)?.ready,
    hidden: secret,
    render: () => <GardenSheet state={OPPONENT_GARDENS[p.id]} dice={null} readOnly={true} />,
  }))

  const rows: ScoreRow[] = [
    {
      id: 'herbs',
      label: 'Herb bed',
      points: { [LOCAL]: regionComplete(state, 'H') ? 10 : 6, 'p-ada': 9, 'p-lin': 5, 'p-kofi': 3 },
    },
    {
      id: 'roots',
      label: 'Root patch',
      points: { [LOCAL]: 7, 'p-ada': 4, 'p-lin': 11, 'p-kofi': 6 },
    },
    {
      id: 'flowers',
      label: 'Flower border',
      points: { [LOCAL]: 5, 'p-ada': 8, 'p-lin': 2, 'p-kofi': 9 },
    },
    { id: 'pond', label: 'Pond edge', points: { [LOCAL]: 4, 'p-ada': 3, 'p-lin': 6, 'p-kofi': 5 } },
    {
      id: 'harvest',
      label: 'Harvest',
      points: {
        [LOCAL]: state.harvest.reduce<number>((s, v) => s + (v ?? 0), 0),
        'p-ada': 12,
        'p-lin': 13,
        'p-kofi': 9,
      },
    },
    {
      id: 'water',
      label: 'Water milestones',
      points: {
        [LOCAL]: WATER_MILESTONES.filter(m => state.water >= m.at).length * 3,
        'p-ada': 3,
        'p-lin': 0,
        'p-kofi': 3,
      },
    },
  ]

  return (
    <div className={styles.sample}>
      <FlowButtons
        flow={flow}
        onNextRound={nextRound}
        onTriggerBonus={() =>
          flow.setBonus({ id: `${Date.now()}`, title: 'Pond edge complete', detail: '+4 points' })
        }
      />
      <label className={styles.inline}>
        <input type='checkbox' checked={secret} onChange={e => setSecret(e.target.checked)} />
        Secret sheets
      </label>
      <BonusCallout bonus={flow.bonus} />
      {flow.ended ? (
        <ScoreTable players={flow.players} rows={rows} />
      ) : (
        <>
          <div className={styles.sheetArea}>
            <GardenSheet
              state={state}
              dice={confirmed ? null : dice}
              onState={confirmed ? undefined : setState}
            />
          </div>
          <OpponentSheets opponents={opponents} />
          <div className={styles.stickyBar}>
            <RoundBar
              dice={toTray(values, [6, 6])}
              rollKey={rollKey}
              status={<span>Round 7 of 12 · row, column</span>}
              players={flow.players}
              localPlayerId={LOCAL}
              pendingCount={state.pending ? 1 : 0}
              canConfirm={!!state.pending}
              confirmed={confirmed}
              onUndo={() => setState(s => ({ ...s, pending: null }))}
              onConfirm={confirm}
            />
          </div>
        </>
      )}
    </div>
  )
}

// --- Lantern cave -------------------------------------------------------------

function CaveSheet({
  state,
  dice,
  readOnly,
  onState,
}: {
  state: CaveState
  dice: number[] | null
  readOnly?: boolean
  onState?: (next: CaveState) => void
}) {
  const set = (patch: Partial<CaveState>) => onState?.({ ...state, ...patch })
  const { nodes, paths } = caveMap(state, !!dice, readOnly)
  const mustTakeDamage = !!dice && dice.includes(1)
  return (
    <div className={styles.sheet}>
      <NodeMap
        label='Cave map'
        nodes={nodes}
        paths={paths}
        readOnly={readOnly}
        onActivate={node =>
          set({ pending: node.state === 'pending' ? null : { type: 'move', to: node.id } })
        }
        onErase={() => set({ pending: null })}
      />
      <div className={styles.sheetSide}>
        <Track
          label='Lantern oil'
          length={8}
          kind='cross'
          filled={state.health}
          pending={state.pendingDamage}
          available={!readOnly && mustTakeDamage && state.pendingDamage === 0}
          milestones={[{ at: 6, label: 'Dim' }]}
          readOnly={readOnly}
          onActivate={() => set({ pendingDamage: 1 })}
          onErase={() => set({ pendingDamage: 0 })}
        />
        <div>
          <p className={styles.sideLabel}>Loot (the last box is the vault key)</p>
          <SheetGrid
            label='Loot boxes'
            rows={1}
            cols={6}
            cells={
              readOnly
                ? lootCells({ ...state, pending: state.pending }, false)
                : lootCells(state, !!dice)
            }
            readOnly={readOnly}
            onActivate={cell =>
              set({ pending: cell.state === 'pending' ? null : { type: 'loot' } })
            }
            onErase={() => set({ pending: null })}
          />
        </div>
        <div>
          <p className={styles.sideLabel}>Gold (write the dice total)</p>
          <SheetGrid
            label='Gold boxes'
            rows={1}
            cols={3}
            cells={goldCells(state, readOnly || !dice ? null : dice.reduce((a, b) => a + b, 0))}
            readOnly={readOnly}
            onActivate={cell =>
              set({ pending: cell.state === 'pending' ? null : { type: 'gold', index: cell.col } })
            }
            onErase={() => set({ pending: null })}
          />
        </div>
      </div>
    </div>
  )
}

function CaveSample({ latency }: { latency: number }) {
  const flow = useFlow()
  const { values, rollKey, roll } = useSharedRoll(latency, 2)
  const [state, setState] = useState<CaveState>(initialCave)
  const [confirmed, setConfirmed] = useState(false)
  const mustTakeDamage = !!values && values.includes(1)
  const complete = !!state.pending && (!mustTakeDamage || state.pendingDamage === 1)

  function confirm() {
    if (!complete || !values) return
    const p = state.pending
    const next: CaveState = {
      ...state,
      walked: new Set(state.walked),
      gold: [...state.gold],
      pending: null,
      pendingDamage: 0,
    }
    next.health = state.health + state.pendingDamage
    if (p?.type === 'move') {
      next.walked.add(edgeKey(state.current, p.to))
      next.visited = [...state.visited, state.current]
      next.current = p.to
    }
    if (p?.type === 'loot') next.loot = state.loot + 1
    if (p?.type === 'gold') next.gold[p.index] = values[0] + values[1]
    if (next.loot >= 5 && !state.hasKey) {
      next.hasKey = true
      flow.setBonus({
        id: `${Date.now()}`,
        title: 'Vault key found',
        detail: 'The sealed vault opens',
      })
    }
    setState(next)
    setConfirmed(true)
    flow.setPlayers(ps => ps.map(pl => (pl.id === LOCAL ? { ...pl, ready: true } : pl)))
  }

  function nextRound() {
    setState(s => ({ ...s, pending: null, pendingDamage: 0 }))
    setConfirmed(false)
    flow.setPlayers(ps => ps.map(p => ({ ...p, ready: p.id === 'p-lin' })))
    roll()
  }

  // Crawl sheets are secret: opponents show as placeholders.
  const opponents: OpponentSheet[] = BASE_PLAYERS.filter(p => p.id !== LOCAL).map(p => ({
    id: p.id,
    name: p.name,
    hidden: true,
  }))

  const rows: ScoreRow[] = [
    {
      id: 'rooms',
      label: 'Rooms explored',
      points: { [LOCAL]: (state.visited.length + 1) * 2, 'p-ada': 10, 'p-lin': 8, 'p-kofi': 12 },
    },
    {
      id: 'loot',
      label: 'Loot',
      points: { [LOCAL]: state.loot * 2, 'p-ada': 6, 'p-lin': 10, 'p-kofi': 4 },
    },
    {
      id: 'gold',
      label: 'Gold',
      points: {
        [LOCAL]: state.gold.reduce<number>((s, v) => s + (v ?? 0), 0),
        'p-ada': 14,
        'p-lin': 9,
        'p-kofi': 11,
      },
    },
    {
      id: 'oil',
      label: 'Oil left',
      points: { [LOCAL]: 8 - state.health, 'p-ada': 3, 'p-lin': 5, 'p-kofi': 2 },
    },
  ]

  return (
    <div className={styles.sample}>
      <FlowButtons
        flow={flow}
        onNextRound={nextRound}
        onTriggerBonus={() =>
          flow.setBonus({ id: `${Date.now()}`, title: 'Crystal nook charted', detail: '+3 points' })
        }
      />
      <BonusCallout bonus={flow.bonus} />
      {flow.ended ? (
        <ScoreTable players={flow.players} rows={rows} />
      ) : (
        <>
          <div className={styles.sheetArea}>
            <CaveSheet
              state={state}
              dice={confirmed ? null : values}
              onState={confirmed ? undefined : setState}
            />
          </div>
          <p className={styles.hint}>
            Neighbours of your room are reachable. A rolled 1 costs lantern oil before you can
            confirm.
            {caveNeighbours(state).length === 0 ? ' Dead end.' : ''}
          </p>
          <OpponentSheets opponents={opponents} />
          <div className={styles.stickyBar}>
            <RoundBar
              dice={toTray(values, [6, 6])}
              rollKey={rollKey}
              status={<span>Depth 3 · turn 5</span>}
              players={flow.players}
              localPlayerId={LOCAL}
              pendingCount={(state.pending ? 1 : 0) + state.pendingDamage}
              canConfirm={complete}
              confirmed={confirmed}
              onUndo={() =>
                setState(s =>
                  s.pendingDamage ? { ...s, pendingDamage: 0 } : { ...s, pending: null },
                )
              }
              onConfirm={confirm}
            />
          </div>
        </>
      )}
    </div>
  )
}
