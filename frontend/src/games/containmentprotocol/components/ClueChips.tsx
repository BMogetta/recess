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
  /** Systems named by clues; null leaves the chip row out (the colour is known). */
  chips: readonly ClueChip[] | null
  /** Values still possible, the others are left out; null leaves the row out (the value is known). */
  possible: readonly number[] | null
  className?: string
}

/**
 * What the clues say about a hidden card: a lettered chip per system a clue
 * named (an empty dashed chip when none did), and the values 1-5 still
 * possible. Ruled-out values are not drawn, and a row whose answer is known
 * is left out, because the card shows it. Letters keep chips apart without
 * colour.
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
      {chips === null ? null : chips.length === 0 ? (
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
      {possible === null
        ? null
        : BUILD_STEPS.filter(v => possible.includes(v)).map(v => (
            <text key={v} className={styles.value} x={8 + (v - 1) * 17.5} y='27.5'>
              {v}
            </text>
          ))}
    </svg>
  )
}
