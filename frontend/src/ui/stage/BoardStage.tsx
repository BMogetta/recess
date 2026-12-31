import {
  type FocusEvent as ReactFocusEvent,
  type KeyboardEvent as ReactKeyboardEvent,
  type MouseEvent as ReactMouseEvent,
  type ReactNode,
  type PointerEvent as ReactPointerEvent,
  type UIEvent as ReactUIEvent,
  type Ref,
  type RefObject,
  useCallback,
  useEffect,
  useId,
  useImperativeHandle,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { useTranslation } from 'react-i18next'
import { Icon } from '@/ui/icons'
import { pointInBox, readPlane } from '@/ui/plane'
import { STAGE_SCOPE, useActionHotkeys, useHotkeyScope } from '@/ui/shortcuts'
import { testId } from '@/utils/testId'
import styles from './BoardStage.module.css'
import { STAGE_HOTKEYS } from './shortcuts'
import {
  canPan,
  clampView,
  clearCorner,
  fitView,
  type Insets,
  NO_INSETS,
  type Point,
  panBy,
  pinchView,
  revealRect,
  type Size,
  type StageBounds,
  type StageCorner,
  type StageView,
  sameView,
  scaleLimits,
  wheelZoomFactor,
  zoomAt,
  zoomLevel,
  zoomTo,
} from './stageMath'

/** Pixels a pointer travels before a press becomes a pan (clicks stay clicks). */
const PAN_THRESHOLD: Record<string, number> = { mouse: 5, pen: 6, touch: 10 }
const ZOOM_STEP = 1.25
const KEY_PAN = 48

/**
 * Capture a pointer on the stage. A finger lifted between the event and the
 * capture leaves no active pointer, and the browser throws NotFoundError;
 * that pointer is already gone, so there is nothing to capture.
 */
function capturePointer(el: HTMLElement | null, id: number) {
  try {
    el?.setPointerCapture?.(id)
  } catch (err) {
    if (!(err instanceof DOMException && err.name === 'NotFoundError')) throw err
  }
}

export type BoardStageCorner = StageCorner

/** Read-only snapshot of the view, for games that react to zoom. */
export interface BoardStageViewInfo {
  /** CSS scale applied to the content. */
  scale: number
  /** Zoom relative to the fit view (1 = whole board visible). */
  zoom: number
  x: number
  y: number
  /** Whether the content is larger than the viewport (dragging moves it). */
  pannable: boolean
  /** The view follows the fit view (no zoom or pan applied). */
  fitted: boolean
  canZoomIn: boolean
  canZoomOut: boolean
}

/** Imperative API, through `ref`. */
export interface BoardStageHandle {
  zoomIn: () => void
  zoomOut: () => void
  /** Back to the whole content, centered. */
  fit: () => void
  /** Zoom relative to fit, around a viewport point (the center by default). */
  zoomTo: (zoom: number, at?: Point) => void
  panBy: (dx: number, dy: number) => void
  /** Pans the least needed to show an element of the content. */
  reveal: (el: Element) => void
  getView: () => BoardStageViewInfo
}

export interface BoardStageProps {
  children: ReactNode
  /** Accessible name of the stage (for example "Board"). */
  label: string
  /** Largest zoom as a multiple of the fit view. Default 3. */
  maxZoom?: number
  /**
   * Largest scale the fit view may use. 1 (default) never enlarges the
   * content past its natural size; a game with a small natural layout can
   * allow more so big screens use the room.
   */
  maxFitScale?: number
  /** Viewport padding kept clear at fit, for overlays drawn over the stage. */
  insets?: Partial<Insets>
  /**
   * Corner of the zoom controls, or false to hide them. Default top-start,
   * away from the hand and actions at the bottom of a game. The fit view
   * keeps the controls clear on its own; `insets` need not include them.
   */
  controls?: BoardStageCorner | false
  onViewChange?: (view: BoardStageViewInfo) => void
  className?: string
  tid?: string
  ref?: Ref<BoardStageHandle>
}

interface Gesture {
  kind: 'pending' | 'pan' | 'pinch'
  startView: StageView
  start: Point
  startDistance: number
  pointerType: string
}

interface ViewState {
  /** 'fit' follows the fit view through every resize until the user zooms or pans. */
  mode: 'fit' | 'free'
  view: StageView
  /** Discrete changes (buttons, keys) ease; gestures follow the pointer exactly. */
  animate: boolean
}

interface SafariGestureEvent extends UIEvent {
  scale: number
  clientX: number
  clientY: number
}

const ZERO: Size = { width: 0, height: 0 }

function isTextInput(el: EventTarget | null): boolean {
  if (!(el instanceof HTMLElement)) return false
  return el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName)
}

function matchesFocusVisible(el: Element): boolean {
  try {
    return el.matches(':focus-visible')
  } catch {
    return true
  }
}

function distance(a: Point, b: Point): number {
  return Math.hypot(a.x - b.x, a.y - b.y)
}

/** Middle of the room the insets leave, where button zooms are centered. */
function roomCenter(b: StageBounds): Point {
  return {
    x: b.insets.left + (b.viewport.width - b.insets.left - b.insets.right) / 2,
    y: b.insets.top + (b.viewport.height - b.insets.top - b.insets.bottom) / 2,
  }
}

/**
 * A client point in viewport pixels. On a tilted table the viewport lies on
 * a plane drawn in perspective, and the point is mapped back onto it, so zoom
 * to cursor, pans and pinches follow the pointer exactly there too.
 */
function viewportPoint(vp: HTMLElement | null, e: { clientX: number; clientY: number }): Point {
  if (!vp) return { x: e.clientX, y: e.clientY }
  const o = vp.getBoundingClientRect()
  const plane = readPlane(vp)
  if (plane) return pointInBox(plane, o, { x: e.clientX, y: e.clientY })
  return { x: e.clientX - o.left, y: e.clientY - o.top }
}

function midpoint(a: Point, b: Point): Point {
  return { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 }
}

/**
 * Pan-and-zoom surface for a game board. The content keeps its natural
 * layout size and is scaled to fit the stage, so on a normal screen the whole
 * board shows without zooming; players can zoom in (pinch, Ctrl/Cmd + wheel,
 * + / -, the controls) and drag to move around. The stage never scrolls and
 * never shows scrollbars.
 *
 * Presses only turn into a pan after a few pixels of travel, so clicks on
 * board buttons keep working. Elements that handle their own drags opt out
 * with a `data-stage-nopan` attribute.
 */
export function BoardStage({
  children,
  label,
  maxZoom = 3,
  maxFitScale = 1,
  insets,
  controls = 'top-start',
  onViewChange,
  className,
  tid = 'board-stage',
  ref,
}: BoardStageProps) {
  const { t } = useTranslation()
  const descId = useId()
  const viewportRef = useRef<HTMLDivElement | null>(null)
  const contentRef = useRef<HTMLDivElement | null>(null)
  const [viewportSize, setViewportSize] = useState<Size>(ZERO)
  const [contentSize, setContentSize] = useState<Size>(ZERO)
  const [state, setState] = useState<ViewState>({
    mode: 'fit',
    view: { scale: 1, x: 0, y: 0 },
    animate: false,
  })
  const [panning, setPanning] = useState(false)
  const stageRef = useRef<HTMLDivElement | null>(null)
  const controlsRef = useRef<HTMLDivElement | null>(null)
  const [controlsBox, setControlsBox] = useState<Size>(ZERO)
  const [announcement, setAnnouncement] = useState('')

  const top = insets?.top ?? NO_INSETS.top
  const right = insets?.right ?? NO_INSETS.right
  const bottom = insets?.bottom ?? NO_INSETS.bottom
  const left = insets?.left ?? NO_INSETS.left

  const bounds: StageBounds = useMemo(() => {
    const b: StageBounds = {
      viewport: viewportSize,
      content: contentSize,
      insets: { top, right, bottom, left },
      maxFitScale,
      maxZoom,
    }
    return controls ? { ...b, insets: clearCorner(b, controls, controlsBox) } : b
  }, [
    viewportSize,
    contentSize,
    top,
    right,
    bottom,
    left,
    maxFitScale,
    maxZoom,
    controls,
    controlsBox,
  ])

  const measured = viewportSize.width > 0 && contentSize.width > 0
  // Derived every render, so a resize never paints one frame at a stale view.
  const view: StageView = !measured
    ? { scale: 1, x: 0, y: 0 }
    : state.mode === 'fit'
      ? fitView(bounds)
      : clampView(state.view, bounds)
  const pannable = measured && canPan(view, bounds)
  const limits = scaleLimits(bounds)

  const live = useRef({ view, bounds, measured })
  live.current = { view, bounds, measured }

  // ---- Measuring ----------------------------------------------------------

  useLayoutEffect(() => {
    const vp = viewportRef.current
    const content = contentRef.current
    if (!vp || !content) return
    const measure = () => {
      const v = { width: vp.clientWidth, height: vp.clientHeight }
      // offset sizes ignore the transform: the natural layout size.
      const c = { width: content.offsetWidth, height: content.offsetHeight }
      setViewportSize(s => (s.width === v.width && s.height === v.height ? s : v))
      setContentSize(s => (s.width === c.width && s.height === c.height ? s : c))
    }
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(vp)
    ro.observe(content)
    return () => ro.disconnect()
  }, [])

  // The controls' corner box, with the same gap on its open sides as from
  // the stage edges, so the fit view leaves them a clear margin.
  useLayoutEffect(() => {
    const el = controlsRef.current
    const stage = stageRef.current
    if (!controls || !el || !stage) {
      setControlsBox(s => (s === ZERO ? s : ZERO))
      return
    }
    const measure = () => {
      // Hidden (display none somewhere above): nothing to measure yet; the
      // observer fires again once the stage gets a size.
      if (el.offsetParent === null) return
      const fromTop = el.offsetTop
      const fromBottom = stage.clientHeight - el.offsetTop - el.offsetHeight
      const fromLeft = el.offsetLeft
      const fromRight = stage.clientWidth - el.offsetLeft - el.offsetWidth
      const gapY = controls.startsWith('top') ? fromTop : fromBottom
      const gapX = controls.endsWith('start') ? fromLeft : fromRight
      const box = { width: el.offsetWidth + 2 * gapX, height: el.offsetHeight + 2 * gapY }
      setControlsBox(s => (s.width === box.width && s.height === box.height ? s : box))
    }
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    ro.observe(stage)
    return () => ro.disconnect()
  }, [controls])

  // ---- View updates -------------------------------------------------------

  const update = useCallback(
    (next: (v: StageView, b: StageBounds) => StageView, animate: boolean, announce = false) => {
      const { view: v, bounds: b, measured: m } = live.current
      if (!m) return
      const n = next(v, b)
      if (sameView(n, v)) return
      // Back at the minimum scale the view is the fit view: follow resizes again.
      const atFit = n.scale <= scaleLimits(b).min + 1e-4
      setState({ mode: atFit ? 'fit' : 'free', view: n, animate })
      if (announce) {
        setAnnouncement(t('boardStage.zoomLevel', { percent: Math.round(zoomLevel(n, b) * 100) }))
      }
    },
    [t],
  )

  const showAll = useCallback(() => {
    setState(s => ({ ...s, mode: 'fit', animate: true }))
    setAnnouncement(t('boardStage.fitted'))
  }, [t])

  const zoomIn = useCallback(
    () => update((v, b) => zoomAt(v, ZOOM_STEP, roomCenter(b), b), true, true),
    [update],
  )
  const zoomOut = useCallback(
    () => update((v, b) => zoomAt(v, 1 / ZOOM_STEP, roomCenter(b), b), true, true),
    [update],
  )

  /** Content-space rectangle of an element inside the content. */
  const contentRect = useCallback((el: Element) => {
    const vp = viewportRef.current
    if (!vp) return null
    const { view: v } = live.current
    const plane = readPlane(vp)
    if (plane) {
      const r = plane.rectToLocal(el.getBoundingClientRect())
      const o = plane.rectToLocal(vp.getBoundingClientRect())
      return {
        x: (r.x - o.x - v.x) / v.scale,
        y: (r.y - o.y - v.y) / v.scale,
        width: r.width / v.scale,
        height: r.height / v.scale,
      }
    }
    const r = el.getBoundingClientRect()
    const o = vp.getBoundingClientRect()
    return {
      x: (r.left - o.left - v.x) / v.scale,
      y: (r.top - o.top - v.y) / v.scale,
      width: r.width / v.scale,
      height: r.height / v.scale,
    }
  }, [])

  const reveal = useCallback(
    (el: Element) => {
      const rect = contentRect(el)
      if (rect) update((v, b) => revealRect(v, rect, b), true)
    },
    [contentRect, update],
  )

  useImperativeHandle(
    ref,
    () => ({
      zoomIn,
      zoomOut,
      fit: showAll,
      zoomTo: (zoom, at) => update((v, b) => zoomTo(v, zoom, b, at), true, true),
      panBy: (dx, dy) => update((v, b) => panBy(v, dx, dy, b), true),
      reveal,
      getView: () => info.current,
    }),
    [zoomIn, zoomOut, showAll, update, reveal],
  )

  const atMin = !measured || view.scale <= limits.min + 1e-4
  const atMax = !measured || view.scale >= limits.max - 1e-4
  const zoom = measured ? zoomLevel(view, bounds) : 1
  const fitted = state.mode === 'fit'
  const info = useRef<BoardStageViewInfo>({
    ...view,
    zoom,
    pannable,
    fitted,
    canZoomIn: !atMax,
    canZoomOut: !atMin,
  })
  info.current = { ...view, zoom, pannable, fitted, canZoomIn: !atMax, canZoomOut: !atMin }

  const onViewChangeRef = useRef(onViewChange)
  onViewChangeRef.current = onViewChange
  // biome-ignore lint/correctness/useExhaustiveDependencies: report each change of what info.current holds
  useEffect(() => {
    onViewChangeRef.current?.(info.current)
  }, [view.scale, view.x, view.y, pannable, fitted, atMin, atMax])

  // ---- Wheel and Safari gestures (non-passive native listeners) ----------

  useEffect(() => {
    const vp = viewportRef.current
    if (!vp) return
    const local = (e: { clientX: number; clientY: number }): Point => viewportPoint(vp, e)
    const onWheel = (e: WheelEvent) => {
      const { view: v, bounds: b, measured: m } = live.current
      if (!m) return
      if (e.ctrlKey || e.metaKey) {
        // Trackpad pinches arrive as ctrl + wheel.
        e.preventDefault()
        const at = local(e)
        update(cur => zoomAt(cur, wheelZoomFactor(e.deltaY, e.deltaMode), at, b), false)
        return
      }
      if (!canPan(v, b)) return
      e.preventDefault()
      const dx = e.shiftKey && e.deltaX === 0 ? e.deltaY : e.deltaX
      const dy = e.shiftKey && e.deltaX === 0 ? 0 : e.deltaY
      update(cur => panBy(cur, -dx, -dy, b), false)
    }
    let gestureStart: StageView | null = null
    const onGestureStart = (e: Event) => {
      e.preventDefault()
      // iOS also fires these for a touch pinch the pointer handlers already
      // follow; use them only for a trackpad pinch (no pointers down).
      if (pointers.current.size > 0) return
      gestureStart = live.current.view
    }
    const onGestureChange = (e: Event) => {
      const g = e as SafariGestureEvent
      e.preventDefault()
      if (!gestureStart || pointers.current.size > 0) return
      const start = gestureStart
      const at = local(g)
      update((_, b) => zoomAt(start, g.scale, at, b), false)
    }
    const onGestureEnd = () => {
      gestureStart = null
    }
    vp.addEventListener('wheel', onWheel, { passive: false })
    vp.addEventListener('gesturestart', onGestureStart)
    vp.addEventListener('gesturechange', onGestureChange)
    vp.addEventListener('gestureend', onGestureEnd)
    return () => {
      vp.removeEventListener('wheel', onWheel)
      vp.removeEventListener('gesturestart', onGestureStart)
      vp.removeEventListener('gesturechange', onGestureChange)
      vp.removeEventListener('gestureend', onGestureEnd)
    }
  }, [update])

  // ---- Pointer gestures ---------------------------------------------------

  const pointers = useRef(new Map<number, Point>())
  const gesture = useRef<Gesture | null>(null)
  const suppressClick = useRef(false)

  const localPoint = (e: { clientX: number; clientY: number }): Point =>
    viewportPoint(viewportRef.current, e)

  function startPending(p: Point, pointerType: string) {
    gesture.current = {
      kind: 'pending',
      startView: live.current.view,
      start: p,
      startDistance: 0,
      pointerType,
    }
  }

  /** Starts (or restarts) a pinch from the current view and the first two pointers. */
  function startPinch(pointerType: string) {
    const [a, b] = [...pointers.current.values()]
    gesture.current = {
      kind: 'pinch',
      startView: live.current.view,
      start: midpoint(a, b),
      startDistance: distance(a, b),
      pointerType,
    }
  }

  function endGesture() {
    pointers.current.clear()
    gesture.current = null
    setPanning(false)
    // A click may follow this pointerup; drop it once, then reset.
    if (suppressClick.current) {
      window.setTimeout(() => {
        suppressClick.current = false
      }, 0)
    }
  }

  function onPointerDown(e: ReactPointerEvent<HTMLDivElement>) {
    if (e.pointerType === 'mouse' && e.button !== 0) return
    if ((e.target as Element).closest?.('[data-stage-nopan]')) return
    const p = localPoint(e)
    pointers.current.set(e.pointerId, p)
    if (pointers.current.size >= 2) {
      startPinch(e.pointerType)
      suppressClick.current = true
      setPanning(true)
      for (const id of pointers.current.keys()) {
        capturePointer(viewportRef.current, id)
      }
    } else if (pointers.current.size === 1) {
      startPending(p, e.pointerType)
    }
  }

  function onPointerMove(e: ReactPointerEvent<HTMLDivElement>) {
    if (!pointers.current.has(e.pointerId)) return
    // Released outside the stage before the pan started (no capture yet).
    if (e.pointerType === 'mouse' && e.buttons === 0) {
      endGesture()
      return
    }
    const p = localPoint(e)
    pointers.current.set(e.pointerId, p)
    const g = gesture.current
    if (!g) return
    if (g.kind === 'pinch' && pointers.current.size >= 2) {
      const [a, b] = [...pointers.current.values()]
      update(
        (_, bnds) =>
          pinchView(g.startView, g.start, g.startDistance, midpoint(a, b), distance(a, b), bnds),
        false,
      )
      return
    }
    const dx = p.x - g.start.x
    const dy = p.y - g.start.y
    if (g.kind === 'pending') {
      const threshold = PAN_THRESHOLD[g.pointerType] ?? 5
      if (Math.hypot(dx, dy) < threshold) return
      if (!canPan(live.current.view, live.current.bounds)) {
        // Nothing to move: let the press be whatever it is (a click).
        gesture.current = null
        return
      }
      g.kind = 'pan'
      suppressClick.current = true
      setPanning(true)
      capturePointer(viewportRef.current, e.pointerId)
    }
    if (g.kind === 'pan') {
      update((_, b) => panBy(g.startView, dx, dy, b), false)
    }
  }

  function onPointerEnd(e: ReactPointerEvent<HTMLDivElement>) {
    if (!pointers.current.delete(e.pointerId)) return
    const g = gesture.current
    if (g?.kind === 'pinch' && pointers.current.size >= 2) {
      // A third finger lifted: continue with the remaining pair.
      startPinch(g.pointerType)
      return
    }
    if (g?.kind === 'pinch' && pointers.current.size === 1) {
      // One finger left: it keeps panning from here.
      const [rest] = [...pointers.current.values()]
      startPending(rest, g.pointerType)
      if (gesture.current) gesture.current.kind = 'pan'
      return
    }
    if (pointers.current.size === 0) endGesture()
  }

  function onClickCapture(e: ReactMouseEvent) {
    if (!suppressClick.current) return
    suppressClick.current = false
    e.preventDefault()
    e.stopPropagation()
  }

  // ---- Keyboard -----------------------------------------------------------

  // Zoom keys come from the player's bindings (`STAGE_HOTKEYS`) and fire
  // while focus is anywhere inside the board; held keys keep zooming.
  useHotkeyScope(STAGE_SCOPE)
  useActionHotkeys([
    {
      hotkey: STAGE_HOTKEYS['stage.zoomIn'],
      run: () => zoomIn(),
      target: viewportRef,
      repeat: true,
    },
    {
      hotkey: STAGE_HOTKEYS['stage.zoomOut'],
      run: () => zoomOut(),
      target: viewportRef,
      repeat: true,
    },
    { hotkey: STAGE_HOTKEYS['stage.fit'], run: showAll, target: viewportRef },
  ])

  function onKeyDown(e: ReactKeyboardEvent<HTMLDivElement>) {
    if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || isTextInput(e.target)) return
    // Arrows only when the stage itself has focus, so board widgets keep theirs.
    if (e.target !== e.currentTarget || !pannable) return
    const step = e.shiftKey ? KEY_PAN * 4 : KEY_PAN
    const delta: Record<string, [number, number]> = {
      ArrowLeft: [step, 0],
      ArrowRight: [-step, 0],
      ArrowUp: [0, step],
      ArrowDown: [0, -step],
    }
    const d = delta[e.key]
    if (!d) return
    e.preventDefault()
    update((v, b) => panBy(v, d[0], d[1], b), true)
  }

  // Keyboard focus moving to a board control the view hides: bring it in.
  function onFocus(e: ReactFocusEvent<HTMLDivElement>) {
    const target = e.target
    if (target === e.currentTarget || !contentRef.current?.contains(target)) return
    if (!pannable || !matchesFocusVisible(target)) return
    reveal(target)
  }

  // Focus can still scroll a clipped box in old engines; undo it.
  function onScroll(e: ReactUIEvent<HTMLDivElement>) {
    e.currentTarget.scrollTop = 0
    e.currentTarget.scrollLeft = 0
  }

  const zoomControls = controls && (
    <ZoomControls
      ref={controlsRef}
      placement={controls}
      onZoomIn={zoomIn}
      onZoomOut={zoomOut}
      onFit={showAll}
      canZoomIn={!atMax}
      canZoomOut={!atMin}
      fitted={fitted}
      tid={tid}
    />
  )
  // DOM order follows the visual order: controls in a top corner are read
  // and tabbed to before the board, controls in a bottom corner after it.
  const controlsFirst = controls !== false && controls.startsWith('top')

  return (
    <div
      ref={stageRef}
      className={[styles.stage, className].filter(Boolean).join(' ')}
      {...testId(tid)}
    >
      {controlsFirst && zoomControls}
      {/* biome-ignore lint/a11y/useSemanticElements: a fieldset would add form chrome to the board */}
      <div
        ref={viewportRef}
        className={styles.viewport}
        role='group'
        aria-label={label}
        aria-describedby={descId}
        // biome-ignore lint/a11y/noNoninteractiveTabindex: the stage takes focus for its zoom and pan keys
        tabIndex={0}
        data-pannable={pannable || undefined}
        data-panning={panning || undefined}
        data-zoom={zoom.toFixed(2)}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={onPointerEnd}
        onPointerCancel={onPointerEnd}
        onClickCapture={onClickCapture}
        onKeyDown={onKeyDown}
        onFocus={onFocus}
        onScroll={onScroll}
        {...testId(`${tid}-viewport`)}
      >
        <div
          ref={contentRef}
          className={styles.content}
          data-measured={measured || undefined}
          data-animate={(state.animate && !panning) || undefined}
          style={
            measured
              ? { transform: `translate(${view.x}px, ${view.y}px) scale(${view.scale})` }
              : undefined
          }
          {...testId(`${tid}-content`)}
        >
          {children}
        </div>
      </div>
      <span id={descId} className={styles.srOnly}>
        {t('boardStage.description')}
      </span>
      <span className={styles.srOnly} role='status' aria-live='polite'>
        {announcement}
      </span>
      {!controlsFirst && zoomControls}
    </div>
  )
}

interface ZoomControlsProps {
  onZoomIn: () => void
  onZoomOut: () => void
  onFit: () => void
  canZoomIn: boolean
  canZoomOut: boolean
  fitted: boolean
  tid: string
  /** Corner inside the stage; omitted when the controls sit elsewhere. */
  placement?: BoardStageCorner
  className?: string
  ref?: Ref<HTMLDivElement>
}

function ZoomControls({
  onZoomIn,
  onZoomOut,
  onFit,
  canZoomIn,
  canZoomOut,
  fitted,
  tid,
  placement,
  className,
  ref,
}: ZoomControlsProps) {
  const { t } = useTranslation()
  return (
    // biome-ignore lint/a11y/useSemanticElements: a fieldset would add form chrome to the controls
    <div
      ref={ref}
      className={[styles.controls, className].filter(Boolean).join(' ')}
      data-placement={placement}
      role='group'
      aria-label={t('boardStage.controls')}
      data-stage-nopan=''
    >
      <button
        type='button'
        className={styles.control}
        onClick={onZoomOut}
        disabled={!canZoomOut}
        aria-label={t('boardStage.zoomOut')}
        title={t('boardStage.zoomOut')}
        {...testId(`${tid}-zoom-out`)}
      >
        <Icon name='minus' />
      </button>
      <button
        type='button'
        className={styles.control}
        onClick={onFit}
        disabled={fitted}
        aria-label={t('boardStage.fit')}
        title={t('boardStage.fit')}
        {...testId(`${tid}-fit`)}
      >
        <Icon name='fit' />
      </button>
      <button
        type='button'
        className={styles.control}
        onClick={onZoomIn}
        disabled={!canZoomIn}
        aria-label={t('boardStage.zoomIn')}
        title={t('boardStage.zoomIn')}
        {...testId(`${tid}-zoom-in`)}
      >
        <Icon name='plus' />
      </button>
    </div>
  )
}

export interface BoardStageControlsProps {
  /** The stage to drive (its `ref`). */
  stage: RefObject<BoardStageHandle | null>
  /** Latest view from the stage's `onViewChange`, for the disabled states. */
  view: BoardStageViewInfo | null
  /** Test id prefix of the buttons (`{tid}-zoom-in`, ...). */
  tid?: string
  className?: string
}

/**
 * Zoom controls placed outside the stage (for example among the table
 * objects), for a stage rendered with `controls={false}`.
 */
export function BoardStageControls({
  stage,
  view,
  tid = 'board-stage',
  className,
}: BoardStageControlsProps) {
  return (
    <ZoomControls
      onZoomIn={() => stage.current?.zoomIn()}
      onZoomOut={() => stage.current?.zoomOut()}
      onFit={() => stage.current?.fit()}
      canZoomIn={view?.canZoomIn ?? true}
      canZoomOut={view?.canZoomOut ?? false}
      fitted={view?.fitted ?? true}
      tid={tid}
      className={className}
    />
  )
}
