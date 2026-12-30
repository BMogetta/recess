import { FitText } from '@/ui/cards'
import { GlyphPaths } from './GlyphPaths'
import type { Glyph } from './heraldry'
import styles from './Pennant.module.css'

interface Props {
  /** Printed value: a digit or a wild range ("1-9"). */
  value: string
  /** Small emblem under the value, so a cascaded card that only shows its
   * pennant still names its faction or order by shape. */
  badge: Glyph
  /** Grid of the badge glyph: shield charges or seal marks. */
  badgeViewBox: string
}

/**
 * Swallow-tailed pennant hanging from the top-left edge of a card, in the
 * card hue (--bw-acc). It stays visible when cards cascade on a post.
 * @package
 */
export function Pennant({ value, badge, badgeViewBox }: Props) {
  return (
    <span className={styles.pennant} aria-hidden='true'>
      <FitText className={styles.value}>{value}</FitText>
      <svg className={styles.badge} viewBox={badgeViewBox} aria-hidden='true'>
        <GlyphPaths glyph={badge} />
      </svg>
    </span>
  )
}
