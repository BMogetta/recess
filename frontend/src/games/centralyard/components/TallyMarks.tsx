import type { CSSProperties } from 'react'
import styles from './TallyMarks.module.css'

/** Path and width (12-unit tall grid) of `count` tally marks in gates of five. @package */
export function tallyPath(count: number): { d: string; width: number } {
  const n = Math.max(0, Math.floor(count))
  const groups = Math.floor(n / 5)
  const rest = n % 5
  const parts: string[] = []
  const f = (v: number) => Number(v.toFixed(2))
  let x = 1.5
  for (let g = 0; g < groups; g++) {
    parts.push(
      `M${x} 1v10M${f(x + 2.4)} 1v10M${f(x + 4.8)} 1v10M${f(x + 7.2)} 1v10M${f(x - 1.2)} 9.5L${f(x + 8.4)} 2.5`,
    )
    x += 12
  }
  for (let i = 0; i < rest; i++) parts.push(`M${f(x + i * 2.4)} 1v10`)
  const width = f(x + Math.max(rest - 1, 0) * 2.4 + 1.5)
  return { d: parts.join(''), width }
}

interface Props {
  count: number
  className?: string
}

/** Tally marks scratched on the slip: how many copies the deck holds. @package */
export function TallyMarks({ count, className }: Props) {
  const { d, width } = tallyPath(count)
  return (
    <svg
      className={className ? `${styles.tally} ${className}` : styles.tally}
      viewBox={`0 0 ${width} 12`}
      style={{ '--tally-ratio': width / 12 } as CSSProperties}
      aria-hidden='true'
      data-count={count}
    >
      <path d={d} />
    </svg>
  )
}
