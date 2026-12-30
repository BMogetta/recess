import type { HTMLAttributes, ReactNode } from 'react'
import styles from './CardFaceFrame.module.css'

export interface CardFaceFrameProps extends HTMLAttributes<HTMLDivElement> {
  children: ReactNode
  /** Draws the shared selection ring inside the face. */
  selected?: boolean
}

/**
 * Root of a game's card face or back: fills the kit card's front or back
 * slot, clips the art to the card corners and marks the element with
 * `data-card-face`, which the card text check (tests/fit/card-text.spec.ts)
 * uses to find every face. Lay the face out in card units (cqw of the kit's
 * `card` container, see the card geometry tokens in global.css) so it
 * scales as one drawing.
 */
export function CardFaceFrame({
  children,
  className,
  selected = false,
  ...rest
}: CardFaceFrameProps) {
  return (
    <div
      className={className ? `${styles.frame} ${className}` : styles.frame}
      data-card-face=''
      data-selected={selected || undefined}
      {...rest}
    >
      {children}
    </div>
  )
}

/** Text for assistive technology only, for faces whose printed text is
 * split across decorative parts (a value on a pennant, a name on a ribbon). */
export function CardSrOnly({ children }: { children: ReactNode }) {
  // data-card-sr: the card text check skips it, it is hidden on purpose.
  return (
    <span className={styles.srOnly} data-card-sr=''>
      {children}
    </span>
  )
}
