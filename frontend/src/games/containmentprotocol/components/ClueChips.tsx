import type { CSSProperties } from 'react'
import { BUILD_STEPS } from './BuildDiagram'
import styles from './ClueChips.module.css'

/** @package */
export interface ClueChip {
  letter: string
  /** CSS colour of the chip. */
  tint: string
}

interface Props {
  /** Small caption over the chips ("Clues"). */
  caption: string
  /** Systems named by clues. */
  chips: readonly ClueChip[]
  /** Values still possible; the others are struck out. */
  possible: readonly number[]
  className?: string
}

/**
 * What the clues say about a hidden card: a lettered chip per system a clue
 * named (an empty dashed chip when none did), and the values 1-5 with the
 * impossible ones struck out. Letters keep chips apart without colour.
 * @package
 */
export function ClueChips({ caption, chips, possible, className }: Props) {
  return (
    <svg
      className={className ? `${styles.clues} ${className}` : styles.clues}
      viewBox='0 0 86 30'
      aria-hidden='true'
    >
      <text className={styles.caption} x='2' y='5.5'>
        {caption}
      </text>
      {chips.length === 0 ? (
        <rect className={styles.empty} x='2' y='8' width='10' height='10' rx='1.5' />
      ) : (
        chips.map((chip, i) => (
          <g key={chip.letter} style={{ '--cp-chip': chip.tint } as CSSProperties}>
            <rect className={styles.chip} x={2 + i * 12} y='8' width='10' height='10' rx='1.5' />
            <text className={styles.letter} x={7 + i * 12} y='15.4'>
              {chip.letter}
            </text>
          </g>
        ))
      )}
      {BUILD_STEPS.map(v => {
        const x = 8 + (v - 1) * 17.5
        const ok = possible.includes(v)
        return (
          <g key={v} data-possible={ok}>
            <text className={ok ? styles.value : styles.ruledOut} x={x} y='27.5'>
              {v}
            </text>
            {!ok && <path className={styles.strike} d={`M${x - 3} 27.5l6-6`} />}
          </g>
        )
      })}
    </svg>
  )
}
