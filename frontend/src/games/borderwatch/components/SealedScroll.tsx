import type { ReactNode } from 'react'
import styles from './SealedScroll.module.css'

/**
 * Notched parchment of an order card, in the order hue (--bw-acc): a
 * diagonal weave and a double frame line. Fills its card; children are laid
 * over it in card units.
 * @package
 */
export function SealedScroll({ children }: { children: ReactNode }) {
  return (
    <span className={styles.scroll}>
      <svg
        className={styles.frame}
        viewBox='0 0 100 140'
        preserveAspectRatio='none'
        aria-hidden='true'
      >
        <polygon
          className={styles.outer}
          points='6,0.6 94,0.6 99.4,6 99.4,134 94,139.4 6,139.4 0.6,134 0.6,6'
        />
        <polygon
          className={styles.inner}
          points='9,4.5 91,4.5 95.5,9 95.5,131 91,135.5 9,135.5 4.5,131 4.5,9'
        />
      </svg>
      {children}
    </span>
  )
}
