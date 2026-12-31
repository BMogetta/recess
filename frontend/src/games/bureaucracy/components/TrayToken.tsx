import type { CSSProperties } from 'react'
import { useReducedMotionPreference } from '@/hooks/useMotionPreference'
import { useSettledCount } from '@/hooks/useSettledCount'
import { DOSSIER_ART, tintColor } from './cardData'
import { DossierGlyph } from './DossierGlyph'
import styles from './TrayToken.module.css'
import { type DossierType, SANCTION_COUNT } from './types'

/** How close a stack is to a sanction, by its count. @package */
export type TrayLevel = 'filed' | 'warning' | 'sanction'

/** @package */
export function trayLevel(count: number): TrayLevel {
  if (count >= SANCTION_COUNT) return 'sanction'
  if (count === SANCTION_COUNT - 1) return 'warning'
  return 'filed'
}

/** How long a newly taken dossier shows its flourish. */
const FRESH_MS = 900

interface Props {
  type: DossierType
  count: number
}

/**
 * One stack of a Liability Tray: as many folder edges as dossiers of the
 * type, the type's glyph on the top folder, and its count. Three of a kind
 * (one away from a sanction) gets a heavy outline and a warning notch; four
 * a crossed seal. The level differs by outline and mark as well as hue.
 * Decorative: the tray row names every stack in words.
 * @package
 */
export function TrayToken({ type, count }: Props) {
  const art = DOSSIER_ART[type]
  const level = trayLevel(count)
  const settled = useSettledCount(count, FRESH_MS)
  const reduced = useReducedMotionPreference()
  const folders = Math.min(count, SANCTION_COUNT)
  return (
    <span
      className={styles.token}
      data-level={level}
      data-fresh={(!reduced && settled < count) || undefined}
      style={{ '--bu-tint': tintColor(art.tint) } as CSSProperties}
      aria-hidden='true'
    >
      <span className={styles.stack}>
        {Array.from({ length: folders }, (_, i) => (
          <span
            // biome-ignore lint/suspicious/noArrayIndexKey: folder edges are positional
            key={i}
            className={styles.folder}
            style={{ '--i': folders - 1 - i } as CSSProperties}
          />
        ))}
        <span className={styles.glyph}>
          <DossierGlyph glyph={art.glyph} />
        </span>
        {level === 'warning' && <span className={styles.notch} />}
        {level === 'sanction' && <span className={styles.cross} />}
      </span>
      <span className={styles.count}>{count}</span>
    </span>
  )
}
