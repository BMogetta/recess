import { AnimatePresence } from 'motion/react'
import { testId } from '@/utils/testId'
import { fanPose } from './animations'
import styles from './OpponentHand.module.css'
import { TableCard } from './TableCard'
import { useAnchor } from './table'
import type { OpponentHandProps } from './types'

const EMPTY = <div />

/**
 * Another player's hand: a small face-down fan sized by count. It registers
 * as a face-down anchor, so a card that player plays can fly out of it and
 * flip on its way to the table.
 */
export function OpponentHand({
  count,
  anchorName,
  label,
  size = 'sm',
  enterFrom,
  exitTo,
  renderBack,
}: OpponentHandProps) {
  const anchorRef = useAnchor(anchorName, true)
  const n = Math.max(0, count)

  return (
    // biome-ignore lint/a11y/useSemanticElements: fieldset would break the fan layout
    <div
      ref={anchorRef}
      className={styles.hand}
      data-size={size}
      role='group'
      aria-label={label ?? `${n} cards`}
      {...testId('opponent-hand')}
    >
      <AnimatePresence initial={false} mode='popLayout'>
        {Array.from({ length: n }, (_, i) => {
          const fan = fanPose(i, n, 18, 1.5)
          return (
            <TableCard
              // biome-ignore lint/suspicious/noArrayIndexKey: hidden cards have no identity beyond position
              key={i}
              id={`${anchorName}:${i}`}
              size={size}
              front={EMPTY}
              back={renderBack?.()}
              faceDown={true}
              pose={{ rotate: fan.rotate, y: fan.y }}
              zIndex={i + 1}
              className={styles.slot}
              enterFrom={enterFrom}
              exitTo={exitTo}
            />
          )
        })}
      </AnimatePresence>
    </div>
  )
}
