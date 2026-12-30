import type { InkId } from './cardData'
import styles from './InkDrawing.module.css'
import { INK_DRAWINGS } from './inkDrawings'

interface Props {
  ink: InkId
  /** Placement on the face; the drawing fills the box it is given. */
  className?: string
}

/** Pen drawing of a good, in the text colour like ballpoint ink. @package */
export function InkDrawing({ ink, className }: Props) {
  return (
    <svg
      className={className ? `${styles.ink} ${className}` : styles.ink}
      viewBox='0 0 48 48'
      aria-hidden='true'
      data-ink={ink}
    >
      {INK_DRAWINGS[ink].map((stroke, i) => (
        <path
          // biome-ignore lint/suspicious/noArrayIndexKey: strokes are static and ordered
          key={i}
          className={styles[stroke.ink]}
          d={stroke.d}
          transform={stroke.transform}
        />
      ))}
    </svg>
  )
}
