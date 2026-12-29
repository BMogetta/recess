import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { GAME_RENDERERS } from '@/games/registry'
import { Coin, type CoinFace, DiceTray, Die, type DieSides, type TrayItem } from '@/ui/dice'
import { testId } from '@/utils/testId'
import styles from './DicePreview.module.css'
import { getFixture } from './fixtures'

const ALL_SIDES: DieSides[] = [4, 6, 8, 10, 12, 20]
const LATENCIES = [0, 400, 1500, -1] as const
type Latency = (typeof LATENCIES)[number]

interface Slot {
  id: string
  kind: 'coin' | DieSides
}

const DEFAULT_SLOTS: Slot[] = [
  { id: 'a', kind: 6 },
  { id: 'b', kind: 6 },
  { id: 'c', kind: 20 },
  { id: 'd', kind: 'coin' },
]

/** Stand-in for the server deciding results. */
function serverResult(kind: Slot['kind']): number | CoinFace {
  if (kind === 'coin') return Math.random() < 0.5 ? 'heads' : 'tails'
  return 1 + Math.floor(Math.random() * kind)
}

function toItems(slots: Slot[], results: Record<string, number | CoinFace | null>): TrayItem[] {
  return slots.map(s =>
    s.kind === 'coin'
      ? { id: s.id, kind: 'coin', result: (results[s.id] as CoinFace | null) ?? null }
      : { id: s.id, kind: 'die', sides: s.kind, value: (results[s.id] as number | null) ?? null },
  )
}

/**
 * Dice kit playground: pick dice, simulate server latency (or a result that
 * never arrives), force values, and reroll, including same-value rerolls.
 */
export function DicePreview() {
  const [slots, setSlots] = useState<Slot[]>(DEFAULT_SLOTS)
  const [results, setResults] = useState<Record<string, number | CoinFace | null>>({
    a: 3,
    b: 5,
    c: 17,
    d: 'heads',
  })
  const [forced, setForced] = useState<Record<string, string>>({})
  const [latency, setLatency] = useState<Latency>(400)
  const [rollKey, setRollKey] = useState(0)
  const [lastSettled, setLastSettled] = useState('')
  const timer = useRef<number | undefined>(undefined)

  useEffect(() => () => window.clearTimeout(timer.current), [])

  function roll(sameValues: boolean) {
    window.clearTimeout(timer.current)
    const next: Record<string, number | CoinFace | null> = {}
    for (const s of slots) {
      const f = forced[s.id]
      if (sameValues && results[s.id] != null) next[s.id] = results[s.id]
      else if (f) next[s.id] = s.kind === 'coin' ? (f as CoinFace) : Number(f)
      else next[s.id] = serverResult(s.kind)
    }
    setRollKey(k => k + 1)
    if (latency === 0) {
      setResults(next)
      return
    }
    setResults(Object.fromEntries(slots.map(s => [s.id, null])))
    if (latency > 0) timer.current = window.setTimeout(() => setResults(next), latency)
  }

  function addSlot(kind: Slot['kind']) {
    const id = `s${Date.now().toString(36)}`
    setSlots(s => [...s, { id, kind }])
    setResults(r => ({ ...r, [id]: kind === 'coin' ? 'tails' : kind }))
  }

  const items = toItems(slots, results)

  return (
    <div className={styles.root} {...testId('dice-preview')}>
      <div className={styles.controls}>
        <fieldset className={styles.group}>
          <legend>Add</legend>
          {ALL_SIDES.map(sides => (
            <button
              key={sides}
              type='button'
              className='btn btn-ghost btn-sm'
              onClick={() => addSlot(sides)}
            >
              d{sides}
            </button>
          ))}
          <button type='button' className='btn btn-ghost btn-sm' onClick={() => addSlot('coin')}>
            Coin
          </button>
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            onClick={() => {
              setSlots([])
              setResults({})
            }}
          >
            Clear
          </button>
        </fieldset>
        <fieldset className={styles.group}>
          <legend>Server latency</legend>
          {LATENCIES.map(l => (
            <button
              key={l}
              type='button'
              className='btn btn-ghost btn-sm'
              aria-pressed={latency === l}
              onClick={() => setLatency(l)}
              {...testId(`dice-latency-${l}`)}
            >
              {l === -1 ? 'Never' : `${l} ms`}
            </button>
          ))}
        </fieldset>
        <fieldset className={styles.group}>
          <legend>Roll</legend>
          <button
            type='button'
            className='btn btn-primary btn-sm'
            onClick={() => roll(false)}
            {...testId('dice-roll')}
          >
            Roll
          </button>
          <button
            type='button'
            className='btn btn-secondary btn-sm'
            onClick={() => roll(true)}
            {...testId('dice-reroll-same')}
          >
            Reroll same values
          </button>
        </fieldset>
      </div>

      <div className={styles.forced}>
        {slots.map(s => (
          <div key={s.id} className={styles.force}>
            <span>{s.kind === 'coin' ? 'Coin' : `d${s.kind}`} result</span>
            {s.kind === 'coin' ? (
              <select
                className='input'
                aria-label='Coin result'
                value={forced[s.id] ?? ''}
                onChange={e => setForced(f => ({ ...f, [s.id]: e.target.value }))}
              >
                <option value=''>server</option>
                <option value='heads'>heads</option>
                <option value='tails'>tails</option>
              </select>
            ) : (
              <input
                className='input'
                type='number'
                aria-label={`d${s.kind} result`}
                min={1}
                max={s.kind}
                placeholder='server'
                value={forced[s.id] ?? ''}
                onChange={e => setForced(f => ({ ...f, [s.id]: e.target.value }))}
              />
            )}
          </div>
        ))}
      </div>

      <section className={styles.surface} data-surface='table' aria-label='On the game table'>
        <span className={styles.surfaceLabel}>Game table</span>
        <DiceTray
          items={items}
          rollKey={rollKey}
          onSettled={i =>
            setLastSettled(JSON.stringify(i.map(x => (x.kind === 'coin' ? x.result : x.value))))
          }
        />
      </section>

      <RootAccessTableCheck items={items} rollKey={rollKey} />

      <section className={styles.plain} data-surface='page' aria-label='On the page'>
        <span className={styles.surfaceLabel}>Page background, every die type</span>
        <div className={styles.row}>
          {ALL_SIDES.map(sides => (
            <Die key={sides} sides={sides} value={sides} size='lg' />
          ))}
          <Coin result='heads' size='lg' />
          <Coin result='tails' size='lg' />
        </div>
      </section>

      <p className={styles.status} {...testId('dice-last-settled')}>
        {lastSettled ? `Last settled: ${lastSettled}` : 'Roll to see results land.'}
      </p>
    </div>
  )
}

const tableFixture = getFixture('rootaccess', 'spectator')
const RootAccessRenderer = GAME_RENDERERS.rootaccess

/**
 * The same dice resting on the real Root Access table: the tray is portalled
 * into the renderer's table element, so the check uses the actual felt.
 */
function RootAccessTableCheck({ items, rollKey }: { items: TrayItem[]; rollKey: number }) {
  const hostRef = useRef<HTMLDivElement | null>(null)
  const [table, setTable] = useState<HTMLElement | null>(null)

  useLayoutEffect(() => {
    // Dev-only lookup: CSS module class names keep their source name in dev.
    const discard = hostRef.current?.querySelector('[data-testid="central-discard"]')
    setTable((discard?.closest('div[class*="table"]') as HTMLElement | null) ?? null)
  }, [])

  if (!RootAccessRenderer) return null
  return (
    <section
      className={styles.onTable}
      data-surface='rootaccess'
      aria-label='On the Root Access table'
    >
      <span className={styles.surfaceLabel}>Root Access table</span>
      <div ref={hostRef} className={styles.onTableGame}>
        <RootAccessRenderer
          gameId='rootaccess'
          gameData={{ current_player_id: tableFixture.currentPlayerId, data: tableFixture.state }}
          localPlayerId={tableFixture.localPlayerId}
          onMove={() => Promise.resolve(false)}
          disabled={true}
          isOver={false}
          players={tableFixture.players}
        />
      </div>
      {table &&
        createPortal(
          <div className={styles.onTableDice}>
            <DiceTray items={items} rollKey={rollKey} size='sm' label='Dice on the table' />
          </div>,
          table,
        )}
    </section>
  )
}
