import { AnimatePresence } from 'motion/react'
import { type KeyboardEvent, useCallback, useLayoutEffect, useRef, useState } from 'react'
import { testId } from '@/utils/testId'
import { fanPose, fanStep, neighbourNudge } from './animations'
import styles from './CardHand.module.css'
import { TableCard } from './TableCard'
import { useAnchor } from './table'
import type { CardEntry, CardHandProps, CardSize } from './types'

function cssEscape(value: string): string {
  // Escape backslashes as well as quotes, or a trailing backslash in an id
  // would break out of the attribute selector.
  return typeof CSS !== 'undefined' && CSS.escape
    ? CSS.escape(value)
    : value.replace(/["\\]/g, '\\$&')
}

const FALLBACK_WIDTH: Record<CardSize, number> = { sm: 60, md: 112, lg: 132 }

/** Measures the hand's inner width and the rendered card width. */
function useHandMetrics(size: CardSize) {
  const ref = useRef<HTMLDivElement | null>(null)
  const [metrics, setMetrics] = useState({ width: 0, cardWidth: FALLBACK_WIDTH[size] })

  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const measure = () => {
      const style = getComputedStyle(el)
      const inner =
        el.clientWidth -
        parseFloat(style.paddingLeft || '0') -
        parseFloat(style.paddingRight || '0')
      const card = el.querySelector<HTMLElement>('[data-card-pose]')
      const cardWidth = card?.offsetWidth || FALLBACK_WIDTH[size]
      setMetrics(m =>
        m.width === inner && m.cardWidth === cardWidth ? m : { width: inner, cardWidth },
      )
    }
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [size])

  return { ref, ...metrics }
}

/**
 * The local player's hand: a fanned row that reflows smoothly as cards come
 * and go, lifts on hover or focus, and plays by click, keyboard or drag.
 *
 * Keyboard: Left / Right / Home / End move between cards, Enter or Space
 * selects (or plays the selected card), Escape clears the selection.
 */
export function CardHand<T>({
  cards,
  renderCard,
  renderBack,
  label = 'Your hand',
  size = 'md',
  spreadAngle = 22,
  selectedId = null,
  selectedIds,
  onSelect,
  onPlay,
  dragToPlay = false,
  inactive = false,
  anchorName,
  enterFrom,
  exitTo,
  decorate,
  renderCaption,
  emptyLabel,
}: CardHandProps<T>) {
  const { ref: measureRef, width, cardWidth } = useHandMetrics(size)
  const anchorRef = useAnchor(anchorName)
  const [hovered, setHovered] = useState<number | null>(null)
  const [focusIndex, setFocusIndex] = useState(0)

  const setContainerRef = useCallback(
    (el: HTMLDivElement | null) => {
      measureRef.current = el
      anchorRef(el)
    },
    [measureRef, anchorRef],
  )

  const count = cards.length
  const step = fanStep(count, width > 0 ? width : count * (cardWidth + 8), cardWidth)
  // Loose hands barely fan; tight hands fan fully, like cards held closer.
  const tightness = Math.max(0, Math.min(1, (cardWidth - step) / (cardWidth * 0.6)))
  const spread = spreadAngle * (0.45 + 0.55 * tightness)
  const rovingIndex = Math.min(focusIndex, Math.max(0, count - 1))

  function activate(entry: CardEntry<T>) {
    if (inactive || entry.disabled) return
    if (onSelect) {
      if (selectedId === entry.id) {
        if (onPlay) onPlay(entry)
        else onSelect(null)
      } else {
        onSelect(entry)
      }
      return
    }
    onPlay?.(entry)
  }

  function focusCard(index: number) {
    const clamped = Math.max(0, Math.min(count - 1, index))
    setFocusIndex(clamped)
    const id = cards[clamped]?.id
    if (!id) return
    // By id, not position: exiting cards can still be in the DOM.
    measureRef.current
      ?.querySelector<HTMLElement>(`[data-card-id="${cssEscape(id)}"] button`)
      ?.focus()
  }

  function handleKeyDown(e: KeyboardEvent, index: number) {
    switch (e.key) {
      case 'ArrowRight':
        e.preventDefault()
        focusCard(index + 1)
        break
      case 'ArrowLeft':
        e.preventDefault()
        focusCard(index - 1)
        break
      case 'Home':
        e.preventDefault()
        focusCard(0)
        break
      case 'End':
        e.preventDefault()
        focusCard(count - 1)
        break
      case 'Escape':
        if (selectedId || (selectedIds && selectedIds.length > 0)) {
          e.preventDefault()
          onSelect?.(null)
        }
        break
    }
  }

  const canInteract = !inactive && Boolean(onSelect || onPlay)
  const captions = renderCaption
    ? cards.map(entry => ({ id: entry.id, node: renderCaption(entry) })).filter(c => c.node)
    : []

  return (
    // biome-ignore lint/a11y/useSemanticElements: fieldset would break the fan layout
    <div
      ref={setContainerRef}
      className={styles.hand}
      data-size={size}
      data-inactive={inactive || undefined}
      data-captions={captions.length > 0 || undefined}
      role='group'
      aria-label={label}
      {...testId('card-hand')}
    >
      {count === 0 && emptyLabel ? <span className={styles.empty}>{emptyLabel}</span> : null}
      {/* Always mounted so caption changes (for example a forced play) are
          announced; the visible copies under the cards are aria-hidden. */}
      <div className={styles.srOnly} role='status' aria-live='polite'>
        {captions.map(c => (
          <span key={c.id}>{c.node} </span>
        ))}
      </div>
      <AnimatePresence mode='popLayout' initial={false}>
        {cards.map((entry, index) => {
          const isSelected = selectedId === entry.id || (selectedIds?.includes(entry.id) ?? false)
          const isHovered = hovered === index
          const fan = fanPose(index, count, spread)
          const nudge =
            isSelected || isHovered ? 0 : neighbourNudge(index, hovered, step, cardWidth)
          let pose = { x: nudge, y: fan.y, rotate: fan.rotate, scale: 1 }
          if (isSelected) {
            pose = { x: 0, y: fan.y - 30, rotate: fan.rotate * 0.4, scale: 1.04 }
          } else if (isHovered) {
            const lift = canInteract && !entry.disabled ? 22 : 10
            pose = {
              x: 0,
              y: fan.y - lift,
              rotate: fan.rotate * 0.3,
              scale: canInteract ? 1.05 : 1.02,
            }
          }

          const playable = canInteract && !entry.disabled
          const caption = captions.find(c => c.id === entry.id)?.node
          return (
            <TableCard
              key={entry.id}
              id={entry.id}
              size={size}
              front={renderCard(entry.data, entry)}
              back={renderBack?.(entry)}
              faceDown={entry.faceDown}
              label={entry.label}
              disabled={entry.disabled}
              selected={isSelected}
              pose={pose}
              zIndex={isSelected || isHovered ? count + 10 : index + 1}
              enterFrom={entry.enterFrom ?? enterFrom}
              exitTo={entry.exitTo ?? exitTo}
              slotStyle={{ marginLeft: index === 0 ? 0 : step - cardWidth }}
              onActivate={canInteract ? () => activate(entry) : undefined}
              buttonProps={{
                tabIndex: index === rovingIndex ? 0 : -1,
                onKeyDown: (e: KeyboardEvent) => handleKeyDown(e, index),
                onFocus: () => {
                  setFocusIndex(index)
                  setHovered(index)
                },
                onBlur: () => setHovered(h => (h === index ? null : h)),
              }}
              slotProps={{
                ...({ 'data-card-id': entry.id } as Record<string, string>),
                onPointerEnter: () => setHovered(index),
                onPointerLeave: () => setHovered(h => (h === index ? null : h)),
                ...testId(`card-hand-slot-${index}`),
              }}
              drag={
                dragToPlay && playable && onPlay
                  ? {
                      onDrop: target => {
                        if (!target) return false
                        // The game may decline (for example, a target is
                        // needed first); the card then springs back.
                        return onPlay(entry, target) !== false
                      },
                    }
                  : undefined
              }
              decorate={decorate ? card => decorate(entry, card) : undefined}
              caption={
                caption ? (
                  <span className={styles.caption} aria-hidden='true'>
                    {caption}
                  </span>
                ) : undefined
              }
            />
          )
        })}
      </AnimatePresence>
    </div>
  )
}
