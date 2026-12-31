import { AnimatePresence } from 'motion/react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { testId } from '@/utils/testId'
import { seededTilt } from './animations'
import styles from './CardZone.module.css'
import { TableCard } from './TableCard'
import { useAnchor, useCardRegistry } from './table'
import type { CardZoneProps } from './types'

const STACK_STEP = 26

/**
 * A place on the table that holds cards: a discard heap ('pile'), a board
 * row ('row' / 'spread') or an overlapping column ('stack'). Cards entering
 * with an id seen elsewhere fly in from there; clicking a card (when
 * `onCardClick` is set) lets a game take it back off the board.
 */
export function CardZone<T>({
  cards,
  renderCard,
  renderBack,
  layout = 'pile',
  label = 'Card zone',
  size = 'md',
  anchorName,
  enterFrom,
  exitTo,
  maxVisible = 5,
  acceptDrop = false,
  onCardClick,
  emptyLabel,
  showCount = false,
  className,
}: CardZoneProps<T>) {
  const registry = useCardRegistry()
  const anchorRef = useAnchor(anchorName)
  const elRef = useRef<HTMLDivElement | null>(null)
  const [dropActive, setDropActive] = useState(false)

  const setRef = useCallback(
    (el: HTMLDivElement | null) => {
      elRef.current = el
      anchorRef(el)
    },
    [anchorRef],
  )

  useEffect(() => {
    const el = elRef.current
    if (!acceptDrop || !anchorName || !el) return
    registry.drops.set(anchorName, { el, setActive: setDropActive })
    return () => {
      registry.drops.delete(anchorName)
    }
  }, [acceptDrop, anchorName, registry])

  const visible = layout === 'pile' ? cards.slice(-maxVisible) : cards

  // Entries that only scroll in or out of the visible window are not real
  // arrivals or departures: no anchor flights for them.
  const prevIds = useRef<Set<string>>(new Set(cards.map(c => c.id)))
  const prevCount = useRef(cards.length)
  const growing = cards.length >= prevCount.current
  // Emptied all at once (a new round): everything goes to the zone's exit
  // anchor, whatever each card's own exit says.
  const cleared = cards.length === 0 && prevCount.current > 1
  const seenBefore = prevIds.current
  useEffect(() => {
    prevIds.current = new Set(cards.map(c => c.id))
    prevCount.current = cards.length
  })
  const isEmpty = cards.length === 0

  return (
    // biome-ignore lint/a11y/useSemanticElements: fieldset would break zone layout
    <div
      ref={setRef}
      className={[styles.zone, className].filter(Boolean).join(' ')}
      data-layout={layout}
      data-size={size}
      data-empty={isEmpty}
      data-drop-active={dropActive || undefined}
      role='group'
      aria-label={label}
      {...testId('card-zone')}
    >
      {isEmpty && emptyLabel ? <span className={styles.emptyLabel}>{emptyLabel}</span> : null}
      <AnimatePresence
        initial={false}
        mode={layout === 'pile' ? 'sync' : 'popLayout'}
        custom={cleared ? { exitTo } : { plain: growing }}
      >
        {visible.map((entry, index) => {
          const depth = visible.length - 1 - index
          let pose = {}
          if (layout === 'pile') {
            pose = { rotate: seededTilt(entry.id), x: -depth * 1.5, y: -depth * 1.5 }
          }
          return (
            <TableCard
              key={entry.id}
              id={entry.id}
              size={size}
              className={styles.entry}
              front={renderCard(entry.data, entry)}
              back={renderBack?.(entry)}
              faceDown={entry.faceDown}
              disabled={entry.disabled}
              label={entry.label}
              hint={entry.hint}
              pose={pose}
              zIndex={index + 1}
              slotStyle={
                layout === 'stack' && index > 0 ? { marginTop: -STACK_STEP * 4 } : undefined
              }
              enterFrom={seenBefore.has(entry.id) ? undefined : (entry.enterFrom ?? enterFrom)}
              exitTo={entry.exitTo ?? exitTo}
              onActivate={onCardClick ? () => onCardClick(entry) : undefined}
            />
          )
        })}
      </AnimatePresence>
      {showCount && cards.length > 0 && (
        <span className={styles.count} aria-hidden='true'>
          {cards.length}
        </span>
      )}
    </div>
  )
}
