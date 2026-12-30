import type { ReactNode } from 'react'
import styles from './BlueprintSheet.module.css'

/**
 * Lab blueprint filling the card: a fine grid on a blue-tinted sheet, edged
 * in the system tint (--cp-tint). Children lie on it in card units.
 * @package
 */
export function BlueprintSheet({ children }: { children: ReactNode }) {
  return <span className={styles.sheet}>{children}</span>
}
