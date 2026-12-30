import { motion } from 'motion/react'
import { useId } from 'react'
import { scaleTransition, useMotionScale } from '@/hooks/useMotionPreference'
import { testId } from '@/utils/testId'
import { flipTransition, flipVariants, liftWhileHover } from './animations'
import styles from './Card.module.css'
import { useReducedCardMotion } from './table'
import type { CardProps } from './types'

/**
 * A single two-sided card. Interactive (a <button>) when it has a click or
 * flip handler, otherwise a static element so display-only cards are not
 * announced as dimmed, disabled buttons.
 *
 * A face-up button is named by the text on its face, followed by `label`, so
 * the name always contains what is printed on the card (WCAG 2.5.3, label in
 * name) and speech users can say what they see.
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
  const motionScale = useMotionScale()
  const interactive = Boolean(onClick || onFlip)

  function handleClick() {
    if (disabled) return
    onClick?.()
    onFlip?.(!faceDown)
  }

  const frontId = useId()
  const labelId = useId()
  const startFace = initialFaceDown ?? faceDown
  const shared = {
    className: styles.card,
    'data-disabled': disabled,
    'data-selected': selected,
    'data-facedown': faceDown,
    variants: flipVariants,
    initial: startFace ? 'faceDown' : 'faceUp',
    animate: faceDown ? 'faceDown' : 'faceUp',
    transition: reduced ? { duration: 0 } : scaleTransition(flipTransition, motionScale),
    ...testId('card'),
  } as const

  const faces = (
    <>
      <div id={frontId} className={styles.front} aria-hidden={faceDown}>
        {front}
      </div>
      <div className={styles.back} aria-hidden={!faceDown}>
        {back ?? <div className={styles.defaultBack} />}
      </div>
    </>
  )

  // Static face-down cards and labelled static cards are images; an unlabelled
  // face-up static card is plain content so its face text is read as is.
  let staticA11y = {}
  if (faceDown) staticA11y = { role: 'img', 'aria-label': 'Face-down card' }
  else if (label) staticA11y = { role: 'img', 'aria-label': label }

  const buttonName = faceDown
    ? { 'aria-label': 'Face-down card' }
    : {
        'aria-labelledby': label ? `${frontId} ${labelId}` : frontId,
        // Only used when the face has no text (labelledby wins otherwise).
        'aria-label': label ?? 'Card',
      }

  return (
    <div className={styles.perspective} data-size={size}>
      {interactive ? (
        <motion.button
          {...shared}
          type='button'
          {...buttonName}
          aria-disabled={disabled || undefined}
          aria-pressed={selected || undefined}
          whileHover={disabled || !hoverLift || reduced ? undefined : liftWhileHover}
          onClick={handleClick}
          {...buttonProps}
          {...motionProps}
        >
          {faces}
          {label && !faceDown && (
            <span id={labelId} hidden={true}>
              {label}
            </span>
          )}
        </motion.button>
      ) : (
        <motion.div {...shared} {...staticA11y} {...motionProps}>
          {faces}
        </motion.div>
      )}
    </div>
  )
}
