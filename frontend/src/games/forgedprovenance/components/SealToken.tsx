import { useReducedMotionPreference } from '@/hooks/useMotionPreference'
import { useSettledCount } from '@/hooks/useSettledCount'
import styles from './SealToken.module.css'
import { SEALS_TO_WIN } from './types'

/** Whether a seal slot is earned. @package */
export type SealState = 'earned' | 'empty'

/** The drawing of each state: a stamped rosette, or a dashed empty ring. */
const ART: Record<SealState, React.ReactNode> = {
  earned: (
    <>
      <path
        className={styles.rosette}
        d='M12 1 L14.6 4.3 L18.7 3.6 L19.4 7.7 L22.7 10.3 L20.6 14 L21.3 18.1 L17.2 18.8 L14.6 22.1 L12 19.5 L9.4 22.1 L6.8 18.8 L2.7 18.1 L3.4 14 L1.3 10.3 L4.6 7.7 L5.3 3.6 L9.4 4.3 Z'
      />
      <circle className={styles.ring} cx='12' cy='11.8' r='5.5' />
      <path className={styles.tick} d='M9.4 12 L11.3 14 L14.8 9.8' />
    </>
  ),
  empty: <circle className={styles.slot} cx='12' cy='12' r='9.5' />,
}

/**
 * One Authentication Seal slot. Decorative: SealTrack names the count.
 * @package
 */
export function SealToken({ state, fresh }: { state: SealState; fresh?: boolean }) {
  return (
    <svg
      className={styles.seal}
      data-state={state}
      data-fresh={fresh || undefined}
      viewBox='0 0 24 24'
      aria-hidden='true'
      focusable='false'
    >
      {ART[state]}
    </svg>
  )
}

/** How long a newly earned seal shows its flourish. */
const FRESH_MS = 900

/**
 * A dealer's Authentication Seals: one slot per seal needed to win, earned
 * ones stamped. The row carries the count in words ("Authentication Seals:
 * 1 of 2").
 * @package
 */
export function SealTrack({ count, label }: { count: number; label: string }) {
  const settled = useSettledCount(count, FRESH_MS)
  const reduced = useReducedMotionPreference()
  return (
    <span className={styles.track} role='img' aria-label={label}>
      {Array.from({ length: SEALS_TO_WIN }, (_, i) => (
        <SealToken
          // biome-ignore lint/suspicious/noArrayIndexKey: seal slots are positional
          key={i}
          state={i < count ? 'earned' : 'empty'}
          fresh={!reduced && i >= settled && i < count}
        />
      ))}
    </span>
  )
}
