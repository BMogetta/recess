import type { ReactNode } from 'react'
import styles from './CaseStamp.module.css'
import type { Glyph, RingPattern, StampFrame } from './cardData'
import { DossierGlyph } from './DossierGlyph'

/** Stamp outlines on a 100 unit grid; the inner ring is the same shape, scaled. */
const FRAMES: Record<StampFrame, (inset: number) => ReactNode> = {
  circle: i => <circle cx='50' cy='50' r={46 - i} />,
  oval: i => <ellipse cx='50' cy='50' rx={47 - i} ry={37 - i} />,
  square: i => <rect x={7 + i} y={7 + i} width={86 - 2 * i} height={86 - 2 * i} rx='6' />,
  hexagon: i => <polygon points={scaled([50, 4, 90, 27, 90, 73, 50, 96, 10, 73, 10, 27], i)} />,
  diamond: i => <polygon points={scaled([50, 3, 97, 50, 50, 97, 3, 50], i)} />,
  octagon: i => (
    <polygon points={scaled([31, 4, 69, 4, 96, 31, 96, 69, 69, 96, 31, 96, 4, 69, 4, 31], i)} />
  ),
  shield: i => (
    <path
      transform={`translate(50 50) scale(${(46 - i) / 46}) translate(-50 -50)`}
      d='M50 4L92 16V48C92 74 72 90 50 97C28 90 8 74 8 48V16Z'
    />
  ),
  ticket: i => (
    <path
      transform={`translate(50 50) scale(${(46 - i) / 46}) translate(-50 -50)`}
      d='M6 10H94V38A12 12 0 0 0 94 62V90H6V62A12 12 0 0 0 6 38Z'
    />
  ),
}

/** Moves each point of a polygon toward the centre by inset units. */
function scaled(points: number[], inset: number): string {
  const k = (46 - inset) / 46
  return points.map(p => (50 + (p - 50) * k).toFixed(1)).join(' ')
}

interface Props {
  frame: StampFrame
  ring: RingPattern
  glyph: Glyph
  className?: string
}

/**
 * A rubber stamp: the type's outline, an inner ring in its pattern and the
 * glyph in the middle, in currentColor. Decorative.
 * @package
 */
export function CaseStamp({ frame, ring, glyph, className }: Props) {
  return (
    <span
      className={className ? `${styles.stamp} ${className}` : styles.stamp}
      data-frame={frame}
      aria-hidden='true'
    >
      <svg className={styles.frame} viewBox='0 0 100 100' aria-hidden='true' focusable='false'>
        <g className={styles.outer}>{FRAMES[frame](0)}</g>
        <g className={styles.inner} data-ring={ring}>
          {FRAMES[frame](8)}
        </g>
      </svg>
      <span className={styles.glyph}>
        <DossierGlyph glyph={glyph} />
      </span>
    </span>
  )
}
