import type { CSSProperties } from 'react'
import { CardFaceFrame } from '@/ui/cards'
import styles from './CardBack.module.css'
import { FolderSheet } from './FolderSheet'

/**
 * Bureaucracy card back: a closed case folder with the municipal seal (a
 * town hall under a ring of dots) in the theme accent. Every back is the
 * same, so a back says nothing about its card.
 * @package
 */
export function CardBack() {
  return (
    <CardFaceFrame
      style={{ '--bu-tint': 'var(--color-interactive)' } as CSSProperties}
      aria-hidden='true'
    >
      <FolderSheet tab={1}>
        <svg className={styles.seal} viewBox='0 0 100 100' aria-hidden='true' focusable='false'>
          <circle className={styles.ring} cx='50' cy='50' r='44' />
          <circle className={styles.dots} cx='50' cy='50' r='37' />
          <path
            className={styles.hall}
            d='M28 70h44M31 64h38M34 46v18M42 46v18M50 46v18M58 46v18M66 46v18M30 46h40L50 32z'
          />
        </svg>
      </FolderSheet>
    </CardFaceFrame>
  )
}
