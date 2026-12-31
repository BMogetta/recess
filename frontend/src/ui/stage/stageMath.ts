// Pure view math for BoardStage. A view places the content inside the
// viewport: content point (cx, cy) shows at viewport point
// (x + cx * scale, y + cy * scale).

export interface Size {
  width: number
  height: number
}

export interface Point {
  x: number
  y: number
}

/** Viewport-space padding kept clear at fit, for overlays such as a status bar. */
export interface Insets {
  top: number
  right: number
  bottom: number
  left: number
}

export interface StageView {
  scale: number
  x: number
  y: number
}

export interface StageBounds {
  viewport: Size
  /** Natural (unscaled) content size. */
  content: Size
  insets: Insets
  /** Largest scale the fit view may use; 1 never enlarges the content. */
  maxFitScale: number
  /** Largest zoom, as a multiple of the fit scale. */
  maxZoom: number
}

export const NO_INSETS: Insets = { top: 0, right: 0, bottom: 0, left: 0 }

function available(b: StageBounds): Size {
  return {
    width: Math.max(1, b.viewport.width - b.insets.left - b.insets.right),
    height: Math.max(1, b.viewport.height - b.insets.top - b.insets.bottom),
  }
}

/** Scale at which the whole content fits the viewport minus its insets. */
export function fitScale(b: StageBounds): number {
  if (b.content.width <= 0 || b.content.height <= 0) return 1
  const a = available(b)
  const s = Math.min(a.width / b.content.width, a.height / b.content.height, b.maxFitScale)
  return s > 0 && Number.isFinite(s) ? s : 1
}

export type StageCorner = 'top-start' | 'top-end' | 'bottom-start' | 'bottom-end'

/**
 * Insets that keep a box in one corner of the viewport (the zoom controls)
 * clear of the content at fit. The box is cleared along whichever edge costs
 * the fit view less scale: below it on a wide board in a tall stage, beside
 * it on a board that already leaves room at the sides. Ties clear vertically.
 */
export function clearCorner(b: StageBounds, corner: StageCorner, box: Size): Insets {
  if (box.width <= 0 || box.height <= 0) return b.insets
  const vertical = corner.startsWith('top') ? 'top' : 'bottom'
  const horizontal = corner.endsWith('start') ? 'left' : 'right'
  const byHeight: Insets = {
    ...b.insets,
    [vertical]: Math.max(b.insets[vertical], box.height),
  }
  const byWidth: Insets = {
    ...b.insets,
    [horizontal]: Math.max(b.insets[horizontal], box.width),
  }
  return fitScale({ ...b, insets: byWidth }) > fitScale({ ...b, insets: byHeight })
    ? byWidth
    : byHeight
}

export function scaleLimits(b: StageBounds): { min: number; max: number } {
  const fit = fitScale(b)
  return { min: fit, max: fit * Math.max(1, b.maxZoom) }
}

/** Zoom relative to fit: 1 is the fit view. */
export function zoomLevel(view: StageView, b: StageBounds): number {
  return view.scale / fitScale(b)
}

function clampAxis(
  pos: number,
  scaled: number,
  viewport: number,
  startInset: number,
  endInset: number,
): number {
  const room = viewport - startInset - endInset
  // Smaller than the room: centered in it, nothing to pan.
  if (scaled <= room) return startInset + (room - scaled) / 2
  // Larger: every edge can be brought clear of the overlays, no further.
  const min = viewport - endInset - scaled
  const max = startInset
  return Math.min(max, Math.max(min, pos))
}

/** Keeps the scale in range and the content where it can be seen. */
export function clampView(view: StageView, b: StageBounds): StageView {
  const { min, max } = scaleLimits(b)
  const scale = Math.min(max, Math.max(min, view.scale))
  return {
    scale,
    x: clampAxis(view.x, b.content.width * scale, b.viewport.width, b.insets.left, b.insets.right),
    y: clampAxis(
      view.y,
      b.content.height * scale,
      b.viewport.height,
      b.insets.top,
      b.insets.bottom,
    ),
  }
}

/** The whole content, centered, at the fit scale. */
export function fitView(b: StageBounds): StageView {
  return clampView({ scale: fitScale(b), x: 0, y: 0 }, b)
}

/** Scales by `factor` keeping the content point under `at` (viewport space) still. */
export function zoomAt(view: StageView, factor: number, at: Point, b: StageBounds): StageView {
  const { min, max } = scaleLimits(b)
  const scale = Math.min(max, Math.max(min, view.scale * factor))
  const k = scale / view.scale
  return clampView({ scale, x: at.x - (at.x - view.x) * k, y: at.y - (at.y - view.y) * k }, b)
}

/** Sets the zoom level (relative to fit) around `at`, the viewport center by default. */
export function zoomTo(view: StageView, level: number, b: StageBounds, at?: Point): StageView {
  const target = fitScale(b) * level
  const center = at ?? { x: b.viewport.width / 2, y: b.viewport.height / 2 }
  return zoomAt(view, target / view.scale, center, b)
}

export function panBy(view: StageView, dx: number, dy: number, b: StageBounds): StageView {
  return clampView({ scale: view.scale, x: view.x + dx, y: view.y + dy }, b)
}

/** True when the scaled content is larger than the room on some axis. */
export function canPan(view: StageView, b: StageBounds): boolean {
  const a = available(b)
  return (
    b.content.width * view.scale > a.width + 0.5 || b.content.height * view.scale > a.height + 0.5
  )
}

/**
 * Two-finger gesture: the start view scaled by the change in finger distance
 * around the start midpoint, then moved with the midpoint.
 */
export function pinchView(
  start: StageView,
  startMid: Point,
  startDistance: number,
  mid: Point,
  distance: number,
  b: StageBounds,
): StageView {
  const factor = startDistance > 0 ? distance / startDistance : 1
  const zoomed = zoomAt(start, factor, startMid, b)
  return panBy(zoomed, mid.x - startMid.x, mid.y - startMid.y, b)
}

/**
 * The smallest pan that brings a content-space rectangle into the room left
 * by the insets (for example a board button that received keyboard focus).
 */
export function revealRect(
  view: StageView,
  rect: { x: number; y: number; width: number; height: number },
  b: StageBounds,
  margin = 8,
): StageView {
  const left = view.x + rect.x * view.scale
  const top = view.y + rect.y * view.scale
  const right = left + rect.width * view.scale
  const bottom = top + rect.height * view.scale
  const minX = b.insets.left + margin
  const maxX = b.viewport.width - b.insets.right - margin
  const minY = b.insets.top + margin
  const maxY = b.viewport.height - b.insets.bottom - margin
  let dx = 0
  let dy = 0
  if (left < minX) dx = minX - left
  else if (right > maxX) dx = maxX - right
  if (top < minY) dy = minY - top
  else if (bottom > maxY) dy = maxY - bottom
  return dx === 0 && dy === 0 ? view : panBy(view, dx, dy, b)
}

/** Wheel delta to a zoom factor; trackpad pinches send small ctrl+wheel deltas. */
export function wheelZoomFactor(deltaY: number, deltaMode: number): number {
  // Line and page modes come from mouse wheels with coarse steps.
  const px = deltaMode === 1 ? deltaY * 16 : deltaMode === 2 ? deltaY * 400 : deltaY
  const clamped = Math.max(-100, Math.min(100, px))
  return Math.exp(-clamped * 0.01)
}

export function sameView(a: StageView, b: StageView): boolean {
  return (
    Math.abs(a.scale - b.scale) < 1e-4 && Math.abs(a.x - b.x) < 0.25 && Math.abs(a.y - b.y) < 0.25
  )
}
