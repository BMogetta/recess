import type { ReactNode } from 'react'
import { FitText } from '@/ui/cards'
import styles from './Ribbon.module.css'

interface Props {
  children: ReactNode
  /** Placement on the face; the ribbon fills the box it is given. */
  className?: string
}

/**
 * Notched banner that carries a name in the card hue (--bw-acc). The text
 * shrinks to fit the banner, never past its notches.
 * @package
 */
export function Ribbon({ children, className }: Props) {
  return (
    <span
      className={className ? `${styles.ribbon} ${className}` : styles.ribbon}
      aria-hidden='true'
    >
      <FitText className={styles.text}>{children}</FitText>
    </span>
  )
}
