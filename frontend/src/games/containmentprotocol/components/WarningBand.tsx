import type { BandPattern } from './cardData'
import styles from './WarningBand.module.css'

/** Warning band across the top of a card, one pattern per system. @package */
export function WarningBand({ pattern }: { pattern: BandPattern }) {
  return <span className={styles.band} data-pattern={pattern} aria-hidden='true' />
}
