import { AnimatePresence } from 'motion/react'
import {
  type KeyboardEvent,
  type PointerEvent,
  useCallback,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'
import { testId } from '@/utils/testId'
import { fanPose, fanStep, inspectPose, neighbourNudge } from './animations'
import styles from './CardHand.module.css'
import { useHandHotkeys } from './shortcuts'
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
 * and go and plays by click, keyboard or drag. A card under the mouse or
 * with keyboard focus stands upright and grows toward the viewer so it reads
 * (the selected card keeps its selected pose instead).
 *
 * Keyboard: Left / Right / Home / End move between cards, Enter or Space
 * selects (or plays the selected card), Escape clears the selection, and
 * the hand keys (1 to 9 by default, `HAND_HOTKEYS`) pick a card by position
 * from anywhere on the page.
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
  // By card id, so a card leaving or joining the hand never passes the
  // state to whichever card takes its place. The mouse wins over focus.
  const [pointerId, setPointerId] = useState<string | null>(null)
  const [focusId, setFocusId] = useState<string | null>(null)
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
  const inspectedId = pointerId ?? focusId
  const hoveredIndex = inspectedId === null ? -1 : cards.findIndex(c => c.id === inspectedId)
  const hovered = hoveredIndex >= 0 ? hoveredIndex : null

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
  // Number keys pick a card by position, as a click on it would.
  useHandHotkeys(
    count,
    index => {
      const entry = cards[index]
      if (entry) activate(entry)
    },
    index => canInteract && !cards[index]?.disabled,
  )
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
          // A selected card stays in its selected pose: the player already
          // chose it, and games open their action UI right above it.
          const isInspected = isHovered && !isSelected
          const fan = fanPose(index, count, spread)
          const nudge = isHovered ? 0 : neighbourNudge(index, hovered, step, cardWidth)
          let pose = { x: nudge, y: fan.y, rotate: fan.rotate, scale: 1 }
          if (isInspected) {
            pose = inspectPose(fan, cardWidth)
          } else if (isSelected) {
            pose = { x: nudge, y: fan.y - 30, rotate: fan.rotate * 0.4, scale: 1.04 }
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
              hint={entry.hint}
              disabled={entry.disabled}
              selected={isSelected}
              pose={pose}
              // An inspected card grows over the table, so it rises above
              // the table's own raised layer (pile counts, buttons), as a
              // flying card does.
              zIndex={
                isInspected ? 'var(--z-dropdown)' : isSelected || isHovered ? count + 10 : index + 1
              }
              enterFrom={entry.enterFrom ?? enterFrom}
              exitTo={entry.exitTo ?? exitTo}
              slotStyle={{ marginLeft: index === 0 ? 0 : step - cardWidth }}
              onActivate={canInteract ? () => activate(entry) : undefined}
              buttonProps={{
                tabIndex: index === rovingIndex ? 0 : -1,
                onKeyDown: (e: KeyboardEvent) => handleKeyDown(e, index),
                onFocus: () => {
                  setFocusIndex(index)
                  setFocusId(entry.id)
                },
                onBlur: () => setFocusId(id => (id === entry.id ? null : id)),
              }}
              slotProps={{
                ...({
                  'data-card-id': entry.id,
                  'data-inspected': isInspected ? '' : undefined,
                } as Record<string, string | undefined>),
                // Touch has no hover: a tap selects, and focus covers the rest.
                onPointerEnter: (e: PointerEvent) => {
                  if (e.pointerType !== 'touch') setPointerId(entry.id)
                },
                onPointerLeave: () => setPointerId(id => (id === entry.id ? null : id)),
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
