import { motion } from 'motion/react'
import type { CSSProperties } from 'react'
import { scaleTransition, useMotionScale } from '@/hooks/useMotionPreference'
import { testId } from '@/utils/testId'
import { poseSpring } from './animations'
import { Card } from './Card'
import styles from './CardPile.module.css'
import { useAnchor } from './table'
import type { CardPileProps } from './types'

const MAX_LAYERS = 3

/**
 * A draw pile. Its thickness follows the card count, and it registers as an
 * anchor so drawn cards visibly leave it (pass the same name as the hand's
 * `enterFrom`).
 */
export function CardPile<T>({
  count,
  faceDown = true,
  topCard,
  renderCard,
  renderBack,
  onDraw,
  anchorName,
  label,
  size = 'md',
}: CardPileProps<T>) {
  const anchorRef = useAnchor(anchorName, faceDown)
  const motionScale = useMotionScale()
  const isEmpty = count === 0
  const layers = Math.min(count, MAX_LAYERS)
  // Edge thickness under the top card, 1px per ~3 cards, capped.
  const thickness = Math.min(8, Math.ceil(count / 3))
  const pileLabel = label ?? `${count} cards remaining`

  return (
    <div
      ref={anchorRef}
      className={styles.pile}
      data-empty={isEmpty}
      data-size={size}
      data-drawable={Boolean(onDraw) && !isEmpty}
      style={{ '--pile-thickness': `${thickness}px` } as CSSProperties}
      title={pileLabel}
      {...testId('card-pile')}
    >
      {isEmpty && <div className={styles.emptyWell} aria-hidden='true' />}
      {Array.from({ length: layers }, (_, i) => {
        const isTop = i === layers - 1
        const depth = layers - 1 - i
        const face = isTop && topCard && renderCard ? renderCard(topCard) : <div />
        return (
          <motion.div
            // biome-ignore lint/suspicious/noArrayIndexKey: pile layers are positional
            key={`layer-${i}`}
            className={styles.layer}
            initial={false}
            animate={{ x: -depth * 2, y: depth * 2 }}
            transition={scaleTransition(poseSpring, motionScale)}
            style={{ zIndex: i }}
          >
            <Card
              size={size}
              front={face}
              back={renderBack?.()}
              faceDown={isTop ? faceDown : true}
              label={isTop ? pileLabel : undefined}
              onClick={isTop && onDraw ? onDraw : undefined}
              disabled={!isTop}
              hoverLift={isTop && Boolean(onDraw)}
            />
          </motion.div>
        )
      })}
      {count > 0 && (
        <span className={styles.count} aria-hidden='true'>
          {count}
        </span>
      )}
    </div>
  )
}
