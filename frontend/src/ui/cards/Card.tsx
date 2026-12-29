import { motion } from 'motion/react'
import { testId } from '@/utils/testId'
import { flipTransition, flipVariants, liftWhileHover } from './animations'
import styles from './Card.module.css'
import { useReducedCardMotion } from './table'
import type { CardProps } from './types'

/**
 * A single two-sided card. Interactive (a <button>) when it has a click or
 * flip handler, otherwise a static element so display-only cards are not
 * announced as dimmed, disabled buttons.
 */
export function Card({
  front,
  back,
  faceDown = false,
  initialFaceDown,
  disabled = false,
  selected = false,
  size = 'md',
  label,
  hoverLift = true,
  onFlip,
  onClick,
  motionProps,
  buttonProps,
}: CardProps) {
  const reduced = useReducedCardMotion()
  const interactive = Boolean(onClick || onFlip)

  function handleClick() {
    if (disabled) return
    onClick?.()
    onFlip?.(!faceDown)
  }

  const ariaLabel = faceDown ? 'Face-down card' : (label ?? 'Face-up card')
  const startFace = initialFaceDown ?? faceDown
  const shared = {
    className: styles.card,
    'data-disabled': disabled,
    'data-selected': selected,
    'data-facedown': faceDown,
    variants: flipVariants,
    initial: startFace ? 'faceDown' : 'faceUp',
    animate: faceDown ? 'faceDown' : 'faceUp',
    transition: reduced ? { duration: 0 } : flipTransition,
    ...testId('card'),
  } as const

  const faces = (
    <>
      <div className={styles.front} aria-hidden={faceDown}>
        {front}
      </div>
      <div className={styles.back} aria-hidden={!faceDown}>
        {back ?? <div className={styles.defaultBack} />}
      </div>
    </>
  )

  return (
    <div className={styles.perspective} data-size={size}>
      {interactive ? (
        <motion.button
          {...shared}
          type='button'
          aria-label={ariaLabel}
          aria-disabled={disabled || undefined}
          aria-pressed={selected || undefined}
          whileHover={disabled || !hoverLift || reduced ? undefined : liftWhileHover}
          onClick={handleClick}
          {...buttonProps}
          {...motionProps}
        >
          {faces}
        </motion.button>
      ) : (
        <motion.div {...shared} role='img' aria-label={ariaLabel} {...motionProps}>
          {faces}
        </motion.div>
      )}
    </div>
  )
}
