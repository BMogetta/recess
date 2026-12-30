import { FitText } from '@/ui/cards'
import type { StampKind } from './cardData'
import styles from './Stamp.module.css'

interface Props {
  kind: StampKind
  main: string
  sub: string
  className?: string
}

/**
 * Rubber stamp with the sale rule, in the card's hue (--cy-acc). The stamp
 * shape is the rule's non-colour cue: round for basic goods, a double box
 * for expensive goods, a dashed oval for favors. Its text shrinks to fit
 * inside the shape.
 * @package
 */
export function Stamp({ kind, main, sub, className }: Props) {
  return (
    <span
      className={className ? `${styles.stamp} ${className}` : styles.stamp}
      data-kind={kind}
      aria-hidden='true'
    >
      <FitText className={styles.text}>
        <b className={styles.main}>{main}</b> <small className={styles.sub}>{sub}</small>
      </FitText>
    </span>
  )
}
