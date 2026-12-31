import type { ReactNode } from 'react'
import styles from './FolderSheet.module.css'

interface Props {
  /** Folder tab position: 0 left, 1 middle, 2 right. */
  tab: 0 | 1 | 2
  /** Printed on the tab (a case code), or nothing. */
  tabLabel?: ReactNode
  children: ReactNode
}

/**
 * A manila case folder filling the card: a tab on top edged in the type
 * tint (--bu-tint) and the folder body under it. Children lie on the body
 * in card units.
 * @package
 */
export function FolderSheet({ tab, tabLabel, children }: Props) {
  return (
    <span className={styles.sheet}>
      <span className={styles.tab} data-tab={tab}>
        {tabLabel}
      </span>
      <span className={styles.body}>{children}</span>
    </span>
  )
}
