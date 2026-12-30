import { animate } from 'motion/react'
import { useEffect, useState } from 'react'
import { useMotionScale, useReducedMotionPreference } from '@/hooks/useMotionPreference'
import { testId } from '@/utils/testId'
import styles from './Sheet.module.css'
import type { ScoreRow, SheetPlayer } from './types'

function CountUp({ to, delay }: { to: number; delay: number }) {
  const reduced = useReducedMotionPreference()
  const motionScale = useMotionScale()
  const [n, setN] = useState(reduced ? to : 0)
  useEffect(() => {
    if (reduced) {
      setN(to)
      return
    }
    const controls = animate(0, to, {
      duration: 0.9 * motionScale,
      delay: delay * motionScale,
      ease: [0.2, 0.8, 0.2, 1],
      onUpdate: v => setN(Math.round(v)),
    })
    return () => controls.stop()
  }, [to, delay, reduced, motionScale])
  // The final number is always in the accessible name, even mid count.
  return (
    <>
      <span className={styles.srOnly}>{to}</span>
      <span aria-hidden='true'>{n}</span>
    </>
  )
}

/** End-of-game breakdown: one row per scoring category, totals and the winner. */
export function ScoreTable({
  players,
  rows,
  caption = 'Final scores',
}: {
  players: Pick<SheetPlayer, 'id' | 'name'>[]
  rows: ScoreRow[]
  caption?: string
}) {
  const totals = Object.fromEntries(
    players.map(p => [p.id, rows.reduce((sum, r) => sum + (r.points[p.id] ?? 0), 0)]),
  )
  const best = Math.max(...players.map(p => totals[p.id]))
  const winners = players.filter(p => totals[p.id] === best)

  return (
    <table className={styles.scoreTable} {...testId('score-table')}>
      <caption>
        {caption}.{' '}
        {winners.length === 1 ? `${winners[0].name} wins with ${best}.` : `Tie at ${best}.`}
      </caption>
      <thead>
        <tr>
          <th scope='col'>Category</th>
          {players.map(p => (
            <th key={p.id} scope='col' data-winner={totals[p.id] === best || undefined}>
              {p.name}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((r, i) => (
          <tr key={r.id}>
            <th scope='row'>{r.label}</th>
            {players.map(p => (
              <td key={p.id}>
                <CountUp to={r.points[p.id] ?? 0} delay={i * 0.12} />
              </td>
            ))}
          </tr>
        ))}
      </tbody>
      <tfoot>
        <tr>
          <th scope='row'>Total</th>
          {players.map(p => (
            <td key={p.id} data-winner={totals[p.id] === best || undefined}>
              <CountUp to={totals[p.id]} delay={rows.length * 0.12} />
              {totals[p.id] === best && (
                <span className={styles.winnerTag}>
                  <span aria-hidden='true'> ★</span>
                  <span className={styles.srOnly}> winner</span>
                </span>
              )}
            </td>
          ))}
        </tr>
      </tfoot>
    </table>
  )
}
