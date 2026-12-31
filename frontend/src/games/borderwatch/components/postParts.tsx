import { useId } from 'react'
import { GlyphPaths } from './GlyphPaths'
import { SEAL_MARKS } from './heraldry'
import styles from './postParts.module.css'
import type { PostSide, PostView } from './postView'

/*
 * Primitives of the post drawing, on the 96x64 grid of the marker box:
 * terrain badges in the top corners, claim chevrons on the flanks, the
 * numeral, the owner hatching and the crossed swords of a fight.
 */

/** @package */
export const POST_VIEWBOX = '0 0 96 64'

/** Root class of the drawing: owner and claimant accents. @package */
export const postRootClass = styles.root

/** An SVG id that is safe inside url(#...). @package */
export function useSvgId(prefix: string): string {
  return `${prefix}-${useId().replace(/[^\w-]/g, '')}`
}

/**
 * Diagonal hatching in the owner accent: the opponent's secured mark is
 * always hatched, the bottom player's always solid, so the two differ by
 * pattern as well as hue.
 * @package
 */
export function HatchPattern({ id }: { id: string }) {
  return (
    <pattern
      id={id}
      patternUnits='userSpaceOnUse'
      width='6'
      height='6'
      patternTransform='rotate(45)'
    >
      <rect className={styles.hatchBg} width='6' height='6' />
      <rect className={styles.hatchLine} width='3' height='6' />
    </pattern>
  )
}

interface NumeralProps {
  n: number
  x: number
  y: number
  size: number
  /** Draws a disc behind the number, for busy or hatched grounds. */
  plate?: boolean
  className?: string
}

/** The post number, always upright and always on a plain ground. @package */
export function Numeral({ n, x, y, size, plate, className }: NumeralProps) {
  return (
    <g className={className}>
      {plate && <circle className={styles.plate} cx={x} cy={y} r={size * 0.62} />}
      <text
        className={styles.numeral}
        x={x}
        y={y}
        fontSize={size}
        textAnchor='middle'
        dominantBaseline='central'
      >
        {n}
      </text>
    </g>
  )
}

function Badge({ cx, mark }: { cx: number; mark: 'snowflake' | 'trench' }) {
  const s = 0.56
  return (
    <g className={styles.badge} data-mark={mark}>
      <circle className={styles.badgeDisc} cx={cx} cy='9' r='8.2' />
      <g transform={`translate(${cx - 12 * s} ${9 - 12 * s}) scale(${s})`}>
        <GlyphPaths glyph={SEAL_MARKS[mark]} />
      </g>
    </g>
  )
}

/**
 * Terrain on the post: the Blizzard snowflake (top left) and the Trench
 * ditch (top right), the same glyphs as the order seals. A disc with an
 * edge ring, readable on any design body.
 * @package
 */
export function TerrainBadges({ view }: { view: PostView }) {
  return (
    <>
      {view.blizzard && <Badge cx={9} mark='snowflake' />}
      {view.trench && <Badge cx={87} mark='trench' />}
    </>
  )
}

/**
 * Two stacked chevrons on each flank, pointing at the side that may claim
 * the post (down: the bottom player, up: the opponent). Direction is the
 * cue; the claimant accent only reinforces it.
 * @package
 */
export function ClaimChevrons({ side }: { side: PostSide }) {
  // Chevrons drawn pointing down; the opponent's are mirrored vertically
  // around the middle of the flank.
  const d = 'M-5 0l5 5 5-5 M-5 7l5 5 5-5'
  const flip = side === 'opp' ? ' scale(1 -1) translate(0 -12)' : ''
  return (
    <g className={styles.chevrons} data-side={side}>
      <path className={styles.chevronHalo} d={d} transform={`translate(10 30)${flip}`} />
      <path className={styles.chevron} d={d} transform={`translate(10 30)${flip}`} />
      <path className={styles.chevronHalo} d={d} transform={`translate(86 30)${flip}`} />
      <path className={styles.chevron} d={d} transform={`translate(86 30)${flip}`} />
    </g>
  )
}

/** Crossed swords: cards are on the post and the fight is on. @package */
export function CrossedSwords({ x, y, s = 1 }: { x: number; y: number; s?: number }) {
  // Each blade on a 0..16 box, crossed at its centre.
  const blade = 'M2 14L13 3 M11 1.5l3.5 3.5 M3.5 9.5l3 3 M1 15l2.2-.6.6-2.2'
  return (
    <g className={styles.swords} transform={`translate(${x - 8 * s} ${y - 8 * s}) scale(${s})`}>
      <path className={styles.swordHalo} d={blade} />
      <path className={styles.swordHalo} d={blade} transform='matrix(-1 0 0 1 16 0)' />
      <path className={styles.sword} d={blade} />
      <path className={styles.sword} d={blade} transform='matrix(-1 0 0 1 16 0)' />
    </g>
  )
}
