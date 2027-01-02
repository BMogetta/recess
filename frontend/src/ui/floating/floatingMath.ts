// Pure geometry of floating windows: a rect in viewport pixels (the
// window's fixed position and size) kept inside the viewport and above a
// minimum size. The hook and the components only feed it pointer and key
// deltas.

export interface Size {
  width: number
  height: number
}

export interface Rect extends Size {
  x: number
  y: number
}

/** Edges a window is resized from: the right edge, the bottom edge, the corner. */
export type ResizeEdge = 'e' | 's' | 'se'

/** Pixels one arrow key press moves or resizes a window. */
export const KEY_STEP = 16

function clamp(value: number, lo: number, hi: number): number {
  return Math.min(Math.max(value, lo), Math.max(lo, hi))
}

/**
 * The size kept between the minimum and the viewport. A viewport smaller
 * than the minimum wins, so the window never reaches past its edges.
 */
export function clampSize(size: Size, viewport: Size, min: Size): Size {
  return {
    width: Math.min(Math.max(size.width, min.width), viewport.width),
    height: Math.min(Math.max(size.height, min.height), viewport.height),
  }
}

/** The rect moved and shrunk as little as needed to lie inside the viewport. */
export function clampRect(rect: Rect, viewport: Size, min: Size): Rect {
  const size = clampSize(rect, viewport, min)
  return {
    ...size,
    x: clamp(rect.x, 0, viewport.width - size.width),
    y: clamp(rect.y, 0, viewport.height - size.height),
  }
}

/** The rect moved by a pointer or key delta, kept inside the viewport. */
export function moveRect(rect: Rect, dx: number, dy: number, viewport: Size, min: Size): Rect {
  return clampRect({ ...rect, x: rect.x + dx, y: rect.y + dy }, viewport, min)
}

/**
 * The rect resized from an edge by a delta. The top-left corner stays put
 * while there is room; the size never passes the viewport's right or bottom
 * edge from where the window stands, nor goes under the minimum.
 */
export function resizeRect(
  rect: Rect,
  edge: ResizeEdge,
  dx: number,
  dy: number,
  viewport: Size,
  min: Size,
): Rect {
  const width = edge === 's' ? rect.width : rect.width + dx
  const height = edge === 'e' ? rect.height : rect.height + dy
  return clampRect(
    {
      x: rect.x,
      y: rect.y,
      width: Math.min(width, viewport.width - rect.x),
      height: Math.min(height, viewport.height - rect.y),
    },
    viewport,
    min,
  )
}

/** The delta of an arrow key, or null for any other key. */
export function arrowDelta(key: string, step = KEY_STEP): [number, number] | null {
  switch (key) {
    case 'ArrowLeft':
      return [-step, 0]
    case 'ArrowRight':
      return [step, 0]
    case 'ArrowUp':
      return [0, -step]
    case 'ArrowDown':
      return [0, step]
    default:
      return null
  }
}

/** A stored rect, or null when the value is not one (corrupted, another shape). */
export function parseRect(value: unknown): Rect | null {
  if (typeof value !== 'object' || value === null) return null
  const { x, y, width, height } = value as Record<string, unknown>
  const finite = [x, y, width, height].every(n => typeof n === 'number' && Number.isFinite(n))
  if (!finite || (width as number) <= 0 || (height as number) <= 0) return null
  return { x: x as number, y: y as number, width: width as number, height: height as number }
}

/** Where a panel opens from a small floating anchor (a button), in viewport pixels. */
export interface PanelPlacement {
  /** Left edge of the panel. */
  x: number
  width: number
  /** Top edge when the panel opens below the anchor. */
  top?: number
  /** Distance from the viewport's bottom edge when it opens above. */
  bottom?: number
  /** The height the panel may take on its side without leaving the viewport. */
  maxHeight: number
}

/**
 * Places a panel beside its anchor: toward the larger half of the viewport
 * on each axis, so it has the most room wherever the anchor was dragged,
 * aligned with the anchor's near edge and kept `gap` pixels inside the
 * viewport.
 */
export function placePanel(
  anchor: Rect,
  viewport: Size,
  gap: number,
  maxWidth: number,
): PanelPlacement {
  const width = Math.max(0, Math.min(maxWidth, viewport.width - 2 * gap))
  const alignEnd = anchor.x + anchor.width / 2 > viewport.width / 2
  const x = clamp(
    alignEnd ? anchor.x + anchor.width - width : anchor.x,
    gap,
    viewport.width - gap - width,
  )
  const above = anchor.y + anchor.height / 2 > viewport.height / 2
  if (above) {
    return {
      x,
      width,
      bottom: viewport.height - anchor.y + gap,
      maxHeight: Math.max(0, anchor.y - 2 * gap),
    }
  }
  const top = anchor.y + anchor.height + gap
  return { x, width, top, maxHeight: Math.max(0, viewport.height - top - gap) }
}
