import {
  type KeyboardEvent,
  type PointerEvent,
  useCallback,
  useEffect,
  useRef,
  useState,
} from 'react'
import {
  arrowDelta,
  clampRect,
  moveRect,
  parseRect,
  type Rect,
  type ResizeEdge,
  resizeRect,
  type Size,
} from './floatingMath'
import { loadStored, saveStored } from './storage'

export interface UseFloatingWindowOptions {
  /** localStorage key the position and size are kept under on this device. */
  storageKey: string
  /** The rect before anything is stored, for the current viewport. */
  initial: (viewport: Size) => Rect
  /** Smallest size the window keeps (the viewport wins when it is smaller). */
  minSize: Size
  /** Shift + arrows on the handle resize. Default false. */
  resizable?: boolean
  /**
   * Pixels a press travels before it becomes a drag, so a handle that is
   * also a button keeps its click. Default 0.
   */
  dragThreshold?: number
}

export interface FloatingWindow {
  rect: Rect
  /** A pointer drag or resize is in progress. */
  dragging: boolean
  /** Spread on the drag handle: pointer drag, arrows move, Shift + arrows resize. */
  handleProps: {
    onPointerDown: (e: PointerEvent<HTMLElement>) => void
    onPointerMove: (e: PointerEvent<HTMLElement>) => void
    onPointerUp: (e: PointerEvent<HTMLElement>) => void
    onPointerCancel: (e: PointerEvent<HTMLElement>) => void
    onLostPointerCapture: (e: PointerEvent<HTMLElement>) => void
    onKeyDown: (e: KeyboardEvent<HTMLElement>) => void
  }
  /** Spread on a resize grip for one edge. */
  resizeProps: (edge: ResizeEdge) => {
    onPointerDown: (e: PointerEvent<HTMLElement>) => void
    onPointerMove: (e: PointerEvent<HTMLElement>) => void
    onPointerUp: (e: PointerEvent<HTMLElement>) => void
    onPointerCancel: (e: PointerEvent<HTMLElement>) => void
    onLostPointerCapture: (e: PointerEvent<HTMLElement>) => void
  }
  /**
   * True once after a press that dragged: a handle that is a button calls
   * it from its click to ignore the click that ends a drag.
   */
  consumeDrag: () => boolean
}

/** The visible viewport without scrollbars, where a fixed window may sit. */
export function readViewport(): Size {
  const root = document.documentElement
  return {
    width: root.clientWidth || window.innerWidth,
    height: root.clientHeight || window.innerHeight,
  }
}

interface Gesture {
  pointerId: number
  kind: 'move' | ResizeEdge
  startX: number
  startY: number
  start: Rect
  active: boolean
}

// Presses on a control inside the handle (the close button of a title bar)
// are that control's, not a drag, unless the control is itself marked as a
// drag handle (`data-floating-handle`: a grip button that takes the keys).
const CONTROLS = 'button, a, input, textarea, select, [role="button"]'

function startsOnControl(e: PointerEvent<HTMLElement>): boolean {
  const control = (e.target as Element).closest?.(CONTROLS)
  if (!control || control === e.currentTarget || !e.currentTarget.contains(control)) return false
  return !control.hasAttribute('data-floating-handle')
}

/**
 * Position and size of a window fixed over the page, moved by dragging a
 * handle (mouse, pen or touch) or with the arrow keys on it, optionally
 * resized, always inside the viewport, and kept on this device between
 * visits. The geometry lives in `floatingMath.ts`.
 */
export function useFloatingWindow({
  storageKey,
  initial,
  minSize,
  resizable = false,
  dragThreshold = 0,
}: UseFloatingWindowOptions): FloatingWindow {
  const [rect, setRectState] = useState<Rect>(() => {
    const viewport = readViewport()
    return clampRect(loadStored(storageKey, parseRect) ?? initial(viewport), viewport, minSize)
  })
  const [dragging, setDragging] = useState(false)
  const rectRef = useRef(rect)
  const gesture = useRef<Gesture | null>(null)
  const dragged = useRef(false)
  const minRef = useRef(minSize)
  minRef.current = minSize

  const setRect = useCallback((next: Rect) => {
    rectRef.current = next
    setRectState(next)
  }, [])

  const commit = useCallback(
    (next: Rect) => {
      setRect(next)
      saveStored(storageKey, next)
    },
    [setRect, storageKey],
  )

  // A smaller browser window moves the window back inside. The stored rect
  // stays as the player left it until they move it again.
  useEffect(() => {
    const onResize = () => setRect(clampRect(rectRef.current, readViewport(), minRef.current))
    window.addEventListener('resize', onResize)
    return () => window.removeEventListener('resize', onResize)
  }, [setRect])

  const begin = useCallback(
    (kind: Gesture['kind'], e: PointerEvent<HTMLElement>) => {
      if (e.button !== 0 || (kind === 'move' && startsOnControl(e))) return
      // No text selection or native touch scrolling while dragging.
      e.preventDefault()
      dragged.current = false
      gesture.current = {
        pointerId: e.pointerId,
        kind,
        startX: e.clientX,
        startY: e.clientY,
        start: rectRef.current,
        active: false,
      }
      // Captured only once the press becomes a drag (below), so a click on a
      // label in the handle still reaches it.
      if (kind !== 'move' || dragThreshold === 0) e.currentTarget.setPointerCapture?.(e.pointerId)
    },
    [dragThreshold],
  )

  const onPointerMove = useCallback(
    (e: PointerEvent<HTMLElement>) => {
      const g = gesture.current
      if (!g || g.pointerId !== e.pointerId) return
      const dx = e.clientX - g.startX
      const dy = e.clientY - g.startY
      if (!g.active) {
        const threshold = g.kind === 'move' ? dragThreshold : 0
        if (Math.hypot(dx, dy) < threshold) return
        g.active = true
        setDragging(true)
        e.currentTarget.setPointerCapture?.(e.pointerId)
      }
      const viewport = readViewport()
      setRect(
        g.kind === 'move'
          ? moveRect(g.start, dx, dy, viewport, minRef.current)
          : resizeRect(g.start, g.kind, dx, dy, viewport, minRef.current),
      )
    },
    [dragThreshold, setRect],
  )

  const onPointerEnd = useCallback(
    (e: PointerEvent<HTMLElement>) => {
      const g = gesture.current
      if (!g || g.pointerId !== e.pointerId) return
      gesture.current = null
      if (e.currentTarget.hasPointerCapture?.(e.pointerId)) {
        e.currentTarget.releasePointerCapture(e.pointerId)
      }
      if (!g.active) return
      dragged.current = true
      setDragging(false)
      commit(rectRef.current)
    },
    [commit],
  )

  const onKeyDown = useCallback(
    (e: KeyboardEvent<HTMLElement>) => {
      if (e.altKey || e.ctrlKey || e.metaKey || e.target !== e.currentTarget) return
      const delta = arrowDelta(e.key)
      if (!delta) return
      e.preventDefault()
      const viewport = readViewport()
      commit(
        e.shiftKey && resizable
          ? resizeRect(rectRef.current, 'se', delta[0], delta[1], viewport, minRef.current)
          : moveRect(rectRef.current, delta[0], delta[1], viewport, minRef.current),
      )
    },
    [commit, resizable],
  )

  const consumeDrag = useCallback(() => {
    const was = dragged.current
    dragged.current = false
    return was
  }, [])

  return {
    rect,
    dragging,
    handleProps: {
      onPointerDown: e => begin('move', e),
      onPointerMove,
      onPointerUp: onPointerEnd,
      onPointerCancel: onPointerEnd,
      onLostPointerCapture: onPointerEnd,
      onKeyDown,
    },
    resizeProps: edge => ({
      onPointerDown: e => begin(edge, e),
      onPointerMove,
      onPointerUp: onPointerEnd,
      onPointerCancel: onPointerEnd,
      onLostPointerCapture: onPointerEnd,
    }),
    consumeDrag,
  }
}
