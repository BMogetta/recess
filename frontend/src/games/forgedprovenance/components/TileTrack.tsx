import styles from './TileTrack.module.css'
import { TILES_PER_PLAYER } from './types'

/**
 * A dealer's crates owned, out of the four they started with: a small
 * sealed crate per crate still owned and a slashed dashed slot per crate
 * lost, so the count reads by shape as well as hue. Which crates were lost
 * is never shown. The row carries the count in words.
 * @package
 */
export function TileTrack({ owned, label }: { owned: number; label: string }) {
  return (
    <span className={styles.track} role='img' aria-label={label}>
      {Array.from({ length: TILES_PER_PLAYER }, (_, i) => (
        <svg
          // biome-ignore lint/suspicious/noArrayIndexKey: slots are positional
          key={i}
          className={styles.slot}
          data-state={i < owned ? 'owned' : 'lost'}
          viewBox='0 0 12 12'
          aria-hidden='true'
          focusable='false'
        >
          <rect className={styles.box} x='1' y='1.5' width='10' height='9' rx='1' />
          {i < owned ? (
            <path className={styles.plank} d='M1 6 H11' />
          ) : (
            <path className={styles.slash} d='M2 10 L10 2' />
          )}
        </svg>
      ))}
    </span>
  )
}
