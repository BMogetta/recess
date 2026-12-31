import { type ReactNode, useEffect, useState } from 'react'
import { useReducedMotionPreference } from '@/hooks/useMotionPreference'
import styles from './AccessToken.module.css'

/** @package */
export type AccessTokenState = 'earned' | 'locked'

// A hex security chip on a 24px grid. Earned and locked differ by outline
// (solid or dashed) and glyph (key or padlock), not only by colour.
const HEX = 'M12 2l8.66 5v10L12 22l-8.66-5V7z'

const GLYPHS: Record<AccessTokenState, ReactNode> = {
  earned: (
    <>
      <circle cx='8.5' cy='12' r='2.75' />
      <path d='M11.25 12h7M15.25 12v2.5M17.75 12v3' />
    </>
  ),
  locked: (
    <>
      <path d='M9.75 11V9.25a2.25 2.25 0 0 1 4.5 0V11' />
      <rect x='8.25' y='11' width='7.5' height='5.75' rx='1' />
    </>
  ),
}

interface TokenProps {
  state: AccessTokenState
  /** Just earned: plays the unlock flourish once. */
  fresh?: boolean
}

/**
 * One Access Token. Decorative: the track that holds it carries the count.
 * @package
 */
export function AccessToken({ state, fresh = false }: TokenProps) {
  return (
    <svg
      className={styles.token}
      viewBox='0 0 24 24'
      data-state={state}
      data-fresh={fresh || undefined}
      aria-hidden='true'
      focusable='false'
    >
      <path className={styles.hex} d={HEX} />
      <g className={styles.glyph}>{GLYPHS[state]}</g>
    </svg>
  )
}

/**
 * When a fresh token drops its flourish marker, in ms. An upper bound on the
 * CSS animation at any speed (it ends resting, so a late removal is unseen).
 */
const FRESH_MS = 900

interface TrackProps {
  count: number
  total: number
  /**
   * Accessible name of the whole track ("Access tokens: 3 of 7"). Leave it
   * out where the count is already given as text next to it: the track is
   * then hidden from assistive technology.
   */
  label?: string
  size?: 'sm' | 'md' | 'lg'
}

/**
 * A row of Access Tokens: the earned ones first, then the locked slots still
 * to win. Tokens gained since the last render play a short unlock, skipped
 * when motion is reduced.
 * @package
 */
export function AccessTokenTrack({ count, total, label, size = 'md' }: TrackProps) {
  const reduced = useReducedMotionPreference()
  const [settled, setSettled] = useState(count)
  useEffect(() => {
    if (count <= settled) {
      if (count !== settled) setSettled(count)
      return
    }
    const id = window.setTimeout(() => setSettled(count), FRESH_MS)
    return () => window.clearTimeout(id)
  }, [count, settled])

  const a11y = label ? { role: 'img', 'aria-label': label } : { 'aria-hidden': true as const }
  return (
    <span className={styles.track} data-size={size} {...a11y}>
      {Array.from({ length: total }, (_, i) => (
        <AccessToken
          // biome-ignore lint/suspicious/noArrayIndexKey: tokens are positional slots
          key={i}
          state={i < count ? 'earned' : 'locked'}
          fresh={!reduced && i >= settled && i < count}
        />
      ))}
    </span>
  )
}
