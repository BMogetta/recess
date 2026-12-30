import { useId } from 'react'
import type { ChargeId, DivisionId } from './cardData'
import { GlyphPaths } from './GlyphPaths'
import { CHARGES, DIVISIONS, SHIELD_PATH } from './heraldry'
import styles from './Shield.module.css'

interface Props {
  division: DivisionId
  charge: ChargeId
  className?: string
}

/**
 * Heater shield with a field division in the faction hue (--bw-acc) and the
 * faction charge over it. Decorative: the face names the card.
 * @package
 */
export function Shield({ division, charge, className }: Props) {
  // React ids carry punctuation that is awkward inside url(#...).
  const clip = `bw-shield-${useId().replace(/[^\w-]/g, '')}`
  return (
    <svg
      className={className ? `${styles.shield} ${className}` : styles.shield}
      viewBox='0 0 60 70'
      aria-hidden='true'
      data-division={division}
      data-charge={charge}
    >
      <defs>
        <clipPath id={clip}>
          <path d={SHIELD_PATH} />
        </clipPath>
      </defs>
      <path className={styles.field} d={SHIELD_PATH} />
      <path className={styles.division} d={DIVISIONS[division]} clipPath={`url(#${clip})`} />
      <GlyphPaths glyph={CHARGES[charge]} />
      <path className={styles.edge} d={SHIELD_PATH} />
    </svg>
  )
}
