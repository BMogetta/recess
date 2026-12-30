import type { CSSProperties } from 'react'
import { CardFaceFrame } from '@/ui/cards'
import { BlueprintSheet } from './BlueprintSheet'
import styles from './CardBack.module.css'
import { HazardPlacard } from './HazardPlacard'
import { WarningBand } from './WarningBand'

/**
 * Containment Protocol deck back: a blueprint with a hazard band and an
 * empty sealed placard, in the theme accent.
 * @package
 */
export function CardBack() {
  return (
    <CardFaceFrame
      className={styles.back}
      style={{ '--cp-tint': 'var(--color-interactive)' } as CSSProperties}
      aria-hidden='true'
    >
      <BlueprintSheet>
        <WarningBand pattern='hazard' />
        <HazardPlacard className={styles.placard} shape='sealed' label='' value='' />
        <span className={styles.footBand}>
          <WarningBand pattern='hazard' />
        </span>
      </BlueprintSheet>
    </CardFaceFrame>
  )
}
