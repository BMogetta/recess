import type { PlacardShape } from './cardData'
import styles from './HazardPlacard.module.css'
import { PLACARDS } from './placards'

interface Props {
  shape: PlacardShape
  /** Small label above the value: the system letter, or a word ("SEALED"). */
  label: string
  /** The value, a value clue, or "?". */
  value: string
  className?: string
}

/**
 * Hazard placard in the system's shape with its letter and the value, in the
 * system tint (--cp-tint). SVG text scales with the drawing and a long label
 * is fitted to a fixed length, so it always stays inside the placard.
 * @package
 */
export function HazardPlacard({ shape, label, value, className }: Props) {
  const g = PLACARDS[shape]
  return (
    <svg
      className={className ? `${styles.placard} ${className}` : styles.placard}
      viewBox='0 0 60 60'
      aria-hidden='true'
      data-shape={shape}
    >
      <path className={styles.plate} d={g.outer} />
      <path className={styles.keyline} d={g.inner} />
      <text
        className={styles.label}
        x='30'
        y={g.letterY}
        textLength={label.length > 2 ? 26 : undefined}
        lengthAdjust='spacingAndGlyphs'
      >
        {label}
      </text>
      <text className={styles.value} x='30' y={g.valueY}>
        {value}
      </text>
    </svg>
  )
}
