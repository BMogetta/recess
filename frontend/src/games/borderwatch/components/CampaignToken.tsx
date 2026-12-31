import type { ReactNode } from 'react'
import { useReducedMotionPreference } from '@/hooks/useMotionPreference'
import { useSettledCount } from '@/hooks/useSettledCount'
import { testId } from '@/utils/testId'
import styles from './CampaignToken.module.css'

/**
 * Campaign pieces beside a seat. A secured post is the holder's flag on a
 * pole (the bottom seat's swallow-tailed pennant, the top seat's hatched
 * square banner, as on the board's watchtowers); a post still to win is the
 * same flag as a dashed outline. An order in hand is a sealed letter, an
 * order played is the opened letter with its seal broken in two. Every pair
 * differs by outline and drawing, not only by colour.
 * @package
 */
export type CampaignTokenKind =
  | 'post-self'
  | 'post-opp'
  | 'post-open-self'
  | 'post-open-opp'
  | 'order-sealed'
  | 'order-broken'
  | 'champion'

const POLE = 'M6 3v18M3 21h7'
const PENNANT = 'M6 4h13l-4 4 4 4H6z'
const BANNER = 'M6 4h12v8H6z'
const LETTER =
  'M4.5 7h15a1.5 1.5 0 0 1 1.5 1.5v9a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 17.5v-9A1.5 1.5 0 0 1 4.5 7z'

// Drawn on a 24px grid, one class per part (see the module CSS).
const DRAWINGS: Record<CampaignTokenKind, ReactNode> = {
  'post-self': (
    <>
      <path className={styles.pole} d={POLE} />
      <path className={styles.flag} d={PENNANT} />
    </>
  ),
  'post-opp': (
    <>
      <path className={styles.pole} d={POLE} />
      <path className={styles.flag} d={BANNER} />
      <path className={styles.hatch} d='M10 4l-4 4M14 4l-8 8M18 4l-8 8M18 8l-4 4' />
    </>
  ),
  'post-open-self': (
    <>
      <path className={styles.pole} d={POLE} />
      <path className={styles.flag} d={PENNANT} />
    </>
  ),
  'post-open-opp': (
    <>
      <path className={styles.pole} d={POLE} />
      <path className={styles.flag} d={BANNER} />
    </>
  ),
  'order-sealed': (
    <>
      <path className={styles.paper} d={LETTER} />
      <path className={styles.fold} d='M3.5 8l8.5 5.5L20.5 8' />
      <circle className={styles.seal} cx='12' cy='14' r='3.4' />
    </>
  ),
  'order-broken': (
    <>
      <path className={styles.paper} d={LETTER} />
      <path className={styles.fold} d='M3.5 7.5L12 2.5l8.5 5' />
      <path className={styles.seal} d='M10.6 10.6a3.4 3.4 0 0 0 0 6.8l.9-1.7-1.1-1.7 1.1-1.7z' />
      <path
        className={styles.seal}
        d='M13.4 10.6l-.9 1.7 1.1 1.7-1.1 1.7.9 1.7a3.4 3.4 0 0 0 0-6.8z'
      />
    </>
  ),
  champion: (
    <>
      <path className={styles.crown} d='M4.5 17L3 8l5 4 4-7 4 7 5-4-1.5 9z' />
      <path className={styles.pole} d='M4.5 20h15' />
    </>
  ),
}

interface TokenProps {
  kind: CampaignTokenKind
  /** Just gained: plays the flourish once. */
  fresh?: boolean
}

/** One campaign piece. Decorative: the row that holds it carries the count. @package */
export function CampaignToken({ kind, fresh = false }: TokenProps) {
  return (
    <svg
      className={styles.token}
      viewBox='0 0 24 24'
      data-kind={kind}
      data-fresh={fresh || undefined}
      aria-hidden='true'
      focusable='false'
    >
      {DRAWINGS[kind]}
    </svg>
  )
}

/**
 * When a fresh piece drops its flourish marker, in ms. An upper bound on the
 * CSS animation at any speed (it ends resting, so a late removal is unseen).
 */
const FRESH_MS = 900

interface PostTrackProps {
  count: number
  /** Slots drawn: the majority target, or more once a seat passes it. */
  total: number
  side: 'self' | 'opp'
  /** Accessible name of the row, with the count. */
  label: string
  tid: string
}

/**
 * Posts a seat secured, then the slots still to win up to the majority, with
 * a short visible count. A post just secured runs its flag up the pole,
 * skipped when motion is reduced.
 * @package
 */
export function PostTrack({ count, total, side, label, tid }: PostTrackProps) {
  const reduced = useReducedMotionPreference()
  const settled = useSettledCount(count, FRESH_MS)
  const slots = Math.max(count, total)
  return (
    <span className={styles.row} role='img' aria-label={label} {...testId(tid)}>
      <span className={styles.pieces}>
        {Array.from({ length: slots }, (_, i) => (
          <CampaignToken
            // biome-ignore lint/suspicious/noArrayIndexKey: posts are positional slots
            key={i}
            kind={i < count ? `post-${side}` : `post-open-${side}`}
            fresh={!reduced && i >= settled && i < count}
          />
        ))}
      </span>
      <span className={styles.count}>
        {count}/{total}
      </span>
    </span>
  )
}

interface TallyProps {
  kind: CampaignTokenKind
  count: number
  /** Accessible name of the tally, with the count. */
  label: string
  tid: string
}

/**
 * One piece and its count, for counts with no fixed total (orders played,
 * orders in hand). At zero the piece fades but keeps its drawing. A rise
 * bumps the piece once, skipped when motion is reduced.
 * @package
 */
export function TokenTally({ kind, count, label, tid }: TallyProps) {
  const reduced = useReducedMotionPreference()
  const settled = useSettledCount(count, FRESH_MS)
  return (
    <span
      className={styles.row}
      data-empty={count === 0 || undefined}
      role='img'
      aria-label={label}
      {...testId(tid)}
    >
      <CampaignToken kind={kind} fresh={!reduced && count > settled} />
      <span className={styles.count}>×{count}</span>
    </span>
  )
}

/** Small glyph of a pile caption. @package */
export type PileGlyph = 'troop' | 'order' | 'discard'

const PILE_GLYPHS: Record<PileGlyph, ReactNode> = {
  troop: <path d='M12 3l7 3v5c0 5-3 8-7 10-4-2-7-5-7-10V6z' />,
  order: (
    <>
      <circle cx='12' cy='12' r='8' />
      <circle cx='12' cy='12' r='4.5' />
    </>
  ),
  discard: (
    <>
      <path d='M4 8.5l8.5-3 3.5 11-8.5 3z' />
      <path d='M11 5h8v12h-8' />
    </>
  ),
}

interface PileTagProps {
  glyph: PileGlyph
  name: string
  count?: number
  /** Placement in the pile slot. */
  className?: string
}

/**
 * Caption under a table pile on a swallow-tailed ribbon, with the pile's
 * glyph. Decorative: the pile itself is labelled with its count.
 * @package
 */
export function PileTag({ glyph, name, count, className }: PileTagProps) {
  return (
    <span
      className={className ? `${styles.ribbon} ${className}` : styles.ribbon}
      aria-hidden='true'
    >
      <svg
        className={styles.ribbonShape}
        viewBox='0 0 100 20'
        preserveAspectRatio='none'
        aria-hidden='true'
      >
        <path d='M0 0h100l-6 10 6 10H0l6-10z' />
      </svg>
      <svg className={styles.ribbonGlyph} viewBox='0 0 24 24' aria-hidden='true' focusable='false'>
        {PILE_GLYPHS[glyph]}
      </svg>
      <span className={styles.ribbonName}>{name}</span>
      {count !== undefined && <span className={styles.ribbonCount}>{count}</span>}
    </span>
  )
}
