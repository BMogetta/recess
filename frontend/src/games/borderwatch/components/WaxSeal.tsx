import type { SealMarkId } from './cardData'
import { GlyphPaths } from './GlyphPaths'
import { SEAL_MARKS } from './heraldry'
import styles from './WaxSeal.module.css'

/** Wavy outline of a wax blob on a 50x50 grid. */
function waxPath(cx = 25, cy = 25, r = 21.5, amp = 1.5, lobes = 16, steps = 96): string {
  const pts: string[] = []
  for (let i = 0; i < steps; i++) {
    const t = (2 * Math.PI * i) / steps
    const rr = r + amp * Math.cos(lobes * t)
    pts.push(`${(cx + rr * Math.cos(t)).toFixed(2)} ${(cy + rr * Math.sin(t)).toFixed(2)}`)
  }
  return `M${pts.join('L')}z`
}

const WAX = waxPath()

interface Props {
  mark: SealMarkId
  /** Placement on the face; the seal fills the box it is given. */
  className?: string
}

/**
 * Wax seal in the order hue (--bw-acc) with the order's mark pressed in.
 * @package
 */
export function WaxSeal({ mark, className }: Props) {
  return (
    <svg
      className={className ? `${styles.seal} ${className}` : styles.seal}
      viewBox='0 0 50 50'
      aria-hidden='true'
      data-mark={mark}
    >
      <path className={styles.wax} d={WAX} />
      <circle className={styles.ring} cx='25' cy='25' r='16.5' />
      <g className={styles.mark} transform='translate(13 13)'>
        <GlyphPaths glyph={SEAL_MARKS[mark]} />
      </g>
    </svg>
  )
}
