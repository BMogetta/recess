import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'
import styles from './ModalOverlay.module.css'

interface Props {
  onClose: () => void
  children: React.ReactNode
  className?: string
}

const FOCUSABLE = [
  'a[href]',
  'button:not(:disabled)',
  'input:not(:disabled)',
  'select:not(:disabled)',
  'textarea:not(:disabled)',
  'summary',
  '[tabindex]:not([tabindex="-1"])',
].join(', ')

// Open overlays by mount order. Only the newest one traps focus, so a
// dialog opened from another dialog (or from a popover inside it) owns the
// keyboard until it closes. The order is taken at render, which runs parent
// first even when both dialogs mount in the same commit.
let overlaySeq = 0
const openOverlays = new Set<number>()

function isTopOverlay(order: number): boolean {
  let top = -1
  for (const o of openOverlays) if (o > top) top = o
  return top === order
}

function isVisible(el: HTMLElement): boolean {
  // jsdom has no layout and no checkVisibility: treat everything as visible.
  return typeof el.checkVisibility === 'function'
    ? el.checkVisibility({ visibilityProperty: true })
    : true
}

/** Elements Tab can reach inside `root`, in document order. */
function tabbables(root: HTMLElement): HTMLElement[] {
  const candidates = Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE))
  return candidates.filter(el => {
    if (el.tabIndex < 0 || el.closest('[inert]')) return false
    // Tab reaches one radio per group: the checked one, else the first.
    if (el instanceof HTMLInputElement && el.type === 'radio' && el.name && !el.checked) {
      const group = candidates.filter(
        (c): c is HTMLInputElement =>
          c instanceof HTMLInputElement && c.type === 'radio' && c.name === el.name,
      )
      if (group.some(r => r.checked) || group[0] !== el) return false
    }
    return isVisible(el)
  })
}

function dialogOf(overlay: HTMLElement): HTMLElement {
  return overlay.querySelector<HTMLElement>('[role="dialog"], [role="alertdialog"]') ?? overlay
}

/** First tabbable element, else the dialog's heading, else the dialog itself. */
function focusInitial(overlay: HTMLElement) {
  const dialog = dialogOf(overlay)
  const first = tabbables(dialog)[0]
  if (first) {
    first.focus({ preventScroll: true })
    return
  }
  const headingId = dialog.getAttribute('aria-labelledby')?.trim().split(/\s+/)[0]
  const heading = headingId ? document.getElementById(headingId) : null
  const target = heading && dialog.contains(heading) ? heading : dialog
  if (!target.hasAttribute('tabindex')) target.setAttribute('tabindex', '-1')
  target.focus({ preventScroll: true })
}

/**
 * Accessible modal backdrop. Renders:
 * - A visually-hidden button covering the backdrop to handle click-to-dismiss
 * - Escape key listener for keyboard dismiss
 * - A focus trap: focus moves into the dialog on open (first focusable
 *   element, else the heading named by `aria-labelledby`), Tab and
 *   Shift+Tab wrap inside it, and focus returns to the opener on close.
 *   Popovers portaled from inside the dialog count as inside.
 *
 * Usage:
 *   <ModalOverlay onClose={handleClose}>
 *     <div className={styles.panel} role="dialog" aria-modal="true">
 *       ...
 *     </div>
 *   </ModalOverlay>
 */
export function ModalOverlay({ onClose, children, className }: Props) {
  const { t } = useTranslation()
  const overlayRef = useRef<HTMLDivElement>(null)
  const [order] = useState(() => ++overlaySeq)
  // Read at render, before a child's autoFocus moves focus into the dialog.
  // Known limit: two dialogs mounted in the same commit share this opener,
  // so closing the inner one first can leave focus on <body>.
  const [opener] = useState(() =>
    document.activeElement instanceof HTMLElement ? document.activeElement : null,
  )
  // Last element focused anywhere in this dialog's React tree. Popovers
  // opened inside the dialog are portaled to <body>, outside the overlay's
  // DOM, but their focus events still bubble here through React.
  const lastFocused = useRef<HTMLElement | null>(null)

  useEffect(() => {
    function handleKeyDown(e: KeyboardEvent) {
      // A popover open above this modal handles its own Escape first.
      if (e.key === 'Escape' && !e.defaultPrevented) {
        onClose()
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [onClose])

  useLayoutEffect(() => {
    openOverlays.add(order)
    return () => {
      openOverlays.delete(order)
    }
  }, [order])

  // Focus return runs as a layout cleanup: the dialog is still in the DOM,
  // so it can tell whether focus was inside it before it disappears. Focus
  // that already moved elsewhere on purpose is left alone.
  useLayoutEffect(() => {
    const overlay = overlayRef.current
    return () => {
      const active = document.activeElement
      const wasInside =
        !active ||
        active === document.body ||
        overlay?.contains(active) ||
        active === lastFocused.current
      if (wasInside && opener?.isConnected) opener.focus({ preventScroll: true })
    }
  }, [opener])

  // Runs after the children's effects, so a child that focused something
  // itself (autoFocus, its own logic) keeps it.
  useEffect(() => {
    const overlay = overlayRef.current
    if (!overlay || !isTopOverlay(order) || overlay.contains(document.activeElement)) return
    focusInitial(overlay)
  }, [order])

  useEffect(() => {
    const overlay = overlayRef.current
    if (!overlay) return
    const el: HTMLElement = overlay

    function isInside(node: EventTarget | null): boolean {
      return node instanceof Node && (el.contains(node) || node === lastFocused.current)
    }

    // Document listeners run in the bubble phase, after React has
    // dispatched the event to the dialog's tree (React listens on the root
    // and portal containers). By then `lastFocused` already holds a focused
    // popover element, and a popover's own Tab handling has run.
    function handleTab(e: KeyboardEvent) {
      if (e.key !== 'Tab' || e.defaultPrevented || !isTopOverlay(order)) return
      const active = document.activeElement
      // A popover from inside the dialog manages Tab within itself, and
      // hands focus back to its trigger when Tab leaves it.
      if (active && !el.contains(active) && active === lastFocused.current) return
      const list = tabbables(dialogOf(el))
      if (list.length === 0) {
        e.preventDefault()
        if (!el.contains(active)) focusInitial(el)
        return
      }
      const first = list[0]
      const last = list[list.length - 1]
      if (!active || !el.contains(active)) {
        e.preventDefault()
        ;(e.shiftKey ? last : first).focus()
        return
      }
      // Wrap only at the edges and let the browser handle the rest, so
      // radio groups and native widgets keep their own Tab behaviour.
      if (e.shiftKey) {
        const anyBefore = list.some(
          c => c !== active && c.compareDocumentPosition(active) & Node.DOCUMENT_POSITION_FOLLOWING,
        )
        if (!anyBefore) {
          e.preventDefault()
          last.focus()
        }
      } else {
        const anyAfter = list.some(
          c => c !== active && active.compareDocumentPosition(c) & Node.DOCUMENT_POSITION_FOLLOWING,
        )
        if (!anyAfter) {
          e.preventDefault()
          first.focus()
        }
      }
    }

    // Backstop for focus that leaves by other means (a script, a Tab from
    // an element the edge check did not see).
    function handleFocusIn(e: FocusEvent) {
      if (!isTopOverlay(order) || isInside(e.target)) return
      const back = lastFocused.current
      if (back?.isConnected && back !== e.target) back.focus({ preventScroll: true })
      else focusInitial(el)
    }

    document.addEventListener('keydown', handleTab)
    document.addEventListener('focusin', handleFocusIn)
    return () => {
      document.removeEventListener('keydown', handleTab)
      document.removeEventListener('focusin', handleFocusIn)
    }
  }, [order])

  // Portaled to <body>: a size container (the in-game GameViewport) would
  // otherwise become the containing block of this fixed overlay and clip it.
  return createPortal(
    // biome-ignore lint/a11y/noStaticElementInteractions: onFocus only records where focus is; the dialog role lives on the child
    <div
      ref={overlayRef}
      className={`${styles.overlay} ${className ?? ''}`}
      data-modal-overlay=''
      onFocus={e => {
        lastFocused.current = e.target as HTMLElement
      }}
    >
      <button
        type='button'
        className={styles.backdrop}
        onClick={onClose}
        aria-label={t('common.closeDialog')}
        tabIndex={-1}
      />
      {children}
    </div>,
    document.body,
  )
}
