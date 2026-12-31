import {
  type CSSProperties,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
  type RefObject,
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'
import { createPortal } from 'react-dom'
import { testId as makeTestId } from '@/utils/testId'
import styles from './Popover.module.css'
import { computePosition, type Placement, type PositionResult } from './position'

export type PopoverAnchor = RefObject<HTMLElement | null> | (() => HTMLElement | null)
export type PopoverCloseReason = 'escape' | 'outside' | 'focusout' | 'select'
export type PopoverInitialFocus =
  'first' | 'container' | 'none' | ((panel: HTMLElement) => HTMLElement | null)

const FOCUSABLE = [
  'a[href]',
  'button:not(:disabled)',
  'input:not(:disabled)',
  'select:not(:disabled)',
  'textarea:not(:disabled)',
  '[tabindex]:not([tabindex="-1"])',
].join(', ')

const VIEWPORT_PADDING = 8

// Open popovers, innermost last: only the innermost one answers Escape.
const openStack: symbol[] = []

export interface PopoverProps {
  open: boolean
  /** Called when the popover asks to close. The parent owns `open`. */
  onClose: (reason: PopoverCloseReason) => void
  /** Element the popover is attached to (usually its trigger). */
  anchor: PopoverAnchor
  placement?: Placement
  /** Gap in px between anchor and panel. */
  offset?: number
  id?: string
  role?: 'dialog' | 'menu' | 'listbox' | 'group'
  'aria-label'?: string
  'aria-labelledby'?: string
  /** Where focus goes on open. Defaults to the first focusable element. */
  initialFocus?: PopoverInitialFocus
  /** Return focus to the anchor after Escape or a menu selection. */
  returnFocus?: boolean
  /** Close when focus leaves the panel and its anchor (Tab away). */
  closeOnFocusOut?: boolean
  /** Make the panel at least as wide as its anchor. */
  matchAnchorWidth?: boolean
  /** Drop the default surface (background, border, shadow, padding). */
  unstyled?: boolean
  className?: string
  style?: CSSProperties
  testId?: string
  onKeyDown?: (e: ReactKeyboardEvent<HTMLDivElement>) => void
  children: ReactNode
}

export function resolveAnchor(anchor: PopoverAnchor): HTMLElement | null {
  return typeof anchor === 'function' ? anchor() : anchor.current
}

/**
 * Move focus back to the anchor. For a close button inside the panel:
 * Escape and menu selections already do this.
 */
export function focusAnchor(anchor: PopoverAnchor) {
  resolveAnchor(anchor)?.focus()
}

/**
 * Floating panel anchored to an element. It renders in a portal above the
 * page (`--z-popover`), so it never moves the layout around it, and it
 * flips and shifts to stay inside the viewport.
 *
 * Non-modal: Escape, a click outside, or tabbing away closes it. Nested
 * portals rendered by its children (a confirm dialog, a select) count as
 * inside, because React events bubble through portals.
 *
 * Pair it with `usePopover()` for the trigger's ARIA wiring, or use `Menu`
 * for action menus.
 */
export function Popover({
  open,
  onClose,
  anchor,
  placement = 'bottom-start',
  offset = 6,
  id,
  role = 'dialog',
  'aria-label': ariaLabel,
  'aria-labelledby': ariaLabelledBy,
  initialFocus = 'first',
  returnFocus = true,
  closeOnFocusOut = true,
  matchAnchorWidth = false,
  unstyled = false,
  className,
  style,
  testId,
  onKeyDown,
  children,
}: PopoverProps) {
  if (!open) return null
  return (
    <PopoverPanel
      onClose={onClose}
      anchor={anchor}
      placement={placement}
      offset={offset}
      id={id}
      role={role}
      ariaLabel={ariaLabel}
      ariaLabelledBy={ariaLabelledBy}
      initialFocus={initialFocus}
      returnFocus={returnFocus}
      closeOnFocusOut={closeOnFocusOut}
      matchAnchorWidth={matchAnchorWidth}
      unstyled={unstyled}
      className={className}
      style={style}
      testId={testId}
      onKeyDown={onKeyDown}
    >
      {children}
    </PopoverPanel>
  )
}

interface PanelProps {
  onClose: (reason: PopoverCloseReason) => void
  anchor: PopoverAnchor
  placement: Placement
  offset: number
  id?: string
  role: NonNullable<PopoverProps['role']>
  ariaLabel?: string
  ariaLabelledBy?: string
  initialFocus: PopoverInitialFocus
  returnFocus: boolean
  closeOnFocusOut: boolean
  matchAnchorWidth: boolean
  unstyled: boolean
  className?: string
  style?: CSSProperties
  testId?: string
  onKeyDown?: (e: ReactKeyboardEvent<HTMLDivElement>) => void
  children: ReactNode
}

function PopoverPanel({
  onClose,
  anchor,
  placement,
  offset,
  id,
  role,
  ariaLabel,
  ariaLabelledBy,
  initialFocus,
  returnFocus,
  closeOnFocusOut,
  matchAnchorWidth,
  unstyled,
  className,
  style,
  testId,
  onKeyDown,
  children,
}: PanelProps) {
  const panelRef = useRef<HTMLDivElement>(null)
  const [pos, setPos] = useState<(PositionResult & { minWidth?: number }) | null>(null)
  // Set by React events (which bubble through portals) to tell the native
  // document listener that a pointer press or focus landed inside.
  const pointerInside = useRef(false)
  const focusOutTimer = useRef<number | null>(null)
  const onCloseRef = useRef(onClose)
  onCloseRef.current = onClose
  // Callers may pass a new anchor function every render; read it through a
  // ref so positioning and listeners are not torn down each time.
  const anchorRef = useRef(anchor)
  anchorRef.current = anchor
  const getAnchor = useCallback(() => resolveAnchor(anchorRef.current), [])
  const [token] = useState(() => Symbol('popover'))

  const close = useCallback(
    (reason: PopoverCloseReason) => {
      if (returnFocus && (reason === 'escape' || reason === 'select')) {
        getAnchor()?.focus()
      }
      onCloseRef.current(reason)
    },
    [getAnchor, returnFocus],
  )

  // ── Positioning ─────────────────────────────────────────────────────────
  const update = useCallback(() => {
    const panel = panelRef.current
    if (!panel) return
    const el = getAnchor()
    const viewport = { width: window.innerWidth, height: window.innerHeight }
    const r = el?.getBoundingClientRect()
    // No anchor in the DOM (e.g. its header is not rendered): drop the
    // panel from the top-right corner rather than at 0,0.
    const anchorRect = r
      ? { top: r.top, left: r.left, width: r.width, height: r.height }
      : { top: 0, left: viewport.width - VIEWPORT_PADDING, width: 0, height: 0 }
    const next = computePosition({
      anchor: anchorRect,
      floating: { width: panel.offsetWidth, height: panel.offsetHeight },
      viewport,
      placement,
      offset,
      padding: VIEWPORT_PADDING,
    })
    const minWidth = matchAnchorWidth && r ? Math.round(r.width) : undefined
    setPos(prev =>
      prev &&
      prev.top === next.top &&
      prev.left === next.left &&
      prev.placement === next.placement &&
      prev.maxHeight === next.maxHeight &&
      prev.maxWidth === next.maxWidth &&
      prev.minWidth === minWidth
        ? prev
        : { ...next, minWidth },
    )
  }, [getAnchor, placement, offset, matchAnchorWidth])

  useLayoutEffect(() => {
    update()
  }, [update])

  useEffect(() => {
    let frame = 0
    const schedule = () => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(update)
    }
    window.addEventListener('resize', schedule)
    window.addEventListener('scroll', schedule, true)
    const ro = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(schedule) : null
    if (ro) {
      if (panelRef.current) ro.observe(panelRef.current)
      const el = getAnchor()
      if (el) ro.observe(el)
    }
    return () => {
      cancelAnimationFrame(frame)
      window.removeEventListener('resize', schedule)
      window.removeEventListener('scroll', schedule, true)
      ro?.disconnect()
    }
  }, [update, getAnchor])

  // ── Initial focus ───────────────────────────────────────────────────────
  // Next frame: the panel is hidden until it has been measured and placed,
  // and hidden elements cannot take focus.
  // biome-ignore lint/correctness/useExhaustiveDependencies: focus only once, on open
  useEffect(() => {
    if (initialFocus === 'none') return
    const frame = requestAnimationFrame(() => {
      const panel = panelRef.current
      if (!panel) return
      let target: HTMLElement | null = null
      if (typeof initialFocus === 'function') target = initialFocus(panel)
      else if (initialFocus === 'first') target = panel.querySelector<HTMLElement>(FOCUSABLE)
      ;(target ?? panel).focus({ preventScroll: true })
    })
    return () => cancelAnimationFrame(frame)
  }, [])

  // ── Dismissal ───────────────────────────────────────────────────────────
  useEffect(() => {
    function onPointerDown(e: PointerEvent) {
      const inside = pointerInside.current
      pointerInside.current = false
      if (inside) return
      const target = e.target as Node | null
      // The trigger toggles on its own click; closing here would reopen it.
      if (target && getAnchor()?.contains(target)) return
      close('outside')
    }
    // Capture phase, so the topmost popover handles Escape before a modal
    // underneath it (ModalOverlay ignores an already handled Escape).
    function onKey(e: KeyboardEvent) {
      if (e.key !== 'Escape' || e.defaultPrevented) return
      if (openStack[openStack.length - 1] !== token) return
      // Escape inside a dialog opened from this panel (a confirmation)
      // belongs to that dialog. A dialog that holds the anchor sits under
      // this popover instead, so the popover still closes first there.
      const target = e.target instanceof Element ? e.target : null
      const overlay = target?.closest('[data-modal-overlay]')
      const anchorEl = getAnchor()
      if (overlay && !(anchorEl && overlay.contains(anchorEl))) return
      e.preventDefault()
      close('escape')
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('keydown', onKey, true)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('keydown', onKey, true)
    }
  }, [getAnchor, close, token])

  useEffect(() => {
    openStack.push(token)
    return () => {
      const i = openStack.lastIndexOf(token)
      if (i !== -1) openStack.splice(i, 1)
    }
  }, [token])

  useEffect(
    () => () => {
      if (focusOutTimer.current !== null) window.clearTimeout(focusOutTimer.current)
    },
    [],
  )

  function handleBlur() {
    if (!closeOnFocusOut) return
    if (focusOutTimer.current !== null) window.clearTimeout(focusOutTimer.current)
    // Wait for focus to settle: a focus event from inside (including a
    // nested portal) cancels this before it fires.
    focusOutTimer.current = window.setTimeout(() => {
      focusOutTimer.current = null
      const active = document.activeElement
      const panel = panelRef.current
      if (!panel || !active || active === document.body) return
      if (panel.contains(active)) return
      if (getAnchor()?.contains(active)) return
      close('focusout')
    }, 0)
  }

  // Tab out of the panel: it is portaled to the end of <body>, so the
  // browser would move focus off the page. Hand focus back to the anchor
  // and close; a forward Tab then continues from the anchor to the next
  // control, a backward Tab lands on the anchor itself.
  function handleKeyDown(e: ReactKeyboardEvent<HTMLDivElement>) {
    onKeyDown?.(e)
    if (e.defaultPrevented || e.key !== 'Tab' || !closeOnFocusOut) return
    const panel = panelRef.current
    // Keys from nested portals (a dialog opened from the panel) bubble here
    // through React; they are not ours to handle.
    if (!panel?.contains(e.target as Node)) return
    const focusables = Array.from(panel.querySelectorAll<HTMLElement>(FOCUSABLE)).filter(
      el => el.tabIndex >= 0,
    )
    const active = document.activeElement
    // By position, not identity: the active element may be a roving
    // option with tabindex -1 that is not in the list.
    const leaving =
      role === 'menu' ||
      focusables.length === 0 ||
      !active ||
      (e.shiftKey
        ? !focusables.some(
            el =>
              el !== active &&
              el.compareDocumentPosition(active) & Node.DOCUMENT_POSITION_FOLLOWING,
          )
        : !focusables.some(
            el =>
              el !== active &&
              active.compareDocumentPosition(el) & Node.DOCUMENT_POSITION_FOLLOWING,
          ))
    if (!leaving) return
    const anchorEl = getAnchor()
    if (anchorEl) {
      anchorEl.focus()
      if (e.shiftKey) e.preventDefault()
    }
    onCloseRef.current('focusout')
  }

  function handleFocus() {
    if (focusOutTimer.current !== null) {
      window.clearTimeout(focusOutTimer.current)
      focusOutTimer.current = null
    }
  }

  const side = (pos?.placement ?? placement).split('-')[0]
  const panelStyle = {
    ...style,
    top: pos?.top ?? 0,
    left: pos?.left ?? 0,
    minWidth: pos?.minWidth,
    visibility: pos ? undefined : 'hidden',
    '--popover-max-height': pos ? `${pos.maxHeight}px` : undefined,
    '--popover-max-width': pos ? `${pos.maxWidth}px` : undefined,
  } as CSSProperties

  return createPortal(
    // biome-ignore lint/a11y/noStaticElementInteractions: the handlers only track where focus and presses land; the role comes from props
    // biome-ignore lint/a11y/useAriaPropsSupportedByRole: the role comes from props (dialog, menu, listbox, group), all of which take a label
    <div
      ref={panelRef}
      id={id}
      role={role}
      aria-label={ariaLabel}
      aria-labelledby={ariaLabelledBy}
      aria-modal={role === 'dialog' ? false : undefined}
      tabIndex={-1}
      data-side={side}
      data-popover=''
      className={`${styles.popover} ${unstyled ? '' : styles.surface} ${className ?? ''}`}
      style={panelStyle}
      onPointerDownCapture={() => {
        pointerInside.current = true
      }}
      onFocus={handleFocus}
      onBlur={handleBlur}
      onKeyDown={handleKeyDown}
      {...(testId ? makeTestId(testId) : {})}
    >
      {children}
    </div>,
    document.body,
  )
}

export interface UsePopoverOptions {
  /** `aria-haspopup` value for the trigger. */
  kind?: 'dialog' | 'menu' | 'listbox'
  defaultOpen?: boolean
}

/**
 * Open state plus the ARIA wiring between a trigger and its Popover.
 *
 *   const pop = usePopover()
 *   <button {...pop.triggerProps}>Filters</button>
 *   <Popover {...pop.popoverProps} aria-label='Filters'>...</Popover>
 */
export function usePopover<T extends HTMLElement = HTMLButtonElement>({
  kind = 'dialog',
  defaultOpen = false,
}: UsePopoverOptions = {}) {
  const [open, setOpen] = useState(defaultOpen)
  const anchorRef = useRef<T>(null)
  const id = useId()
  const close = useCallback(() => setOpen(false), [])
  const toggle = useCallback(() => setOpen(o => !o), [])

  return {
    open,
    setOpen,
    close,
    toggle,
    anchorRef,
    id,
    triggerProps: {
      ref: anchorRef,
      'aria-haspopup': kind,
      'aria-expanded': open,
      'aria-controls': open ? id : undefined,
      onClick: toggle,
    },
    popoverProps: {
      open,
      onClose: close,
      anchor: anchorRef as RefObject<HTMLElement | null>,
      id,
    },
  }
}
