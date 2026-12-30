export type Side = 'top' | 'bottom' | 'left' | 'right'
export type Align = 'start' | 'center' | 'end'
export type Placement = Side | `${Side}-start` | `${Side}-end`

export interface Rect {
  top: number
  left: number
  width: number
  height: number
}

export interface Size {
  width: number
  height: number
}

export interface PositionInput {
  anchor: Rect
  floating: Size
  viewport: Size
  placement: Placement
  /** Gap between anchor and floating element. */
  offset: number
  /** Minimum distance kept from every viewport edge. */
  padding: number
}

export interface PositionResult {
  top: number
  left: number
  /** Placement after flipping, so styles can animate from the right side. */
  placement: Placement
  /** Room left on the chosen side; the panel scrolls inside this. */
  maxHeight: number
  maxWidth: number
}

const OPPOSITE: Record<Side, Side> = { top: 'bottom', bottom: 'top', left: 'right', right: 'left' }

export function parsePlacement(placement: Placement): { side: Side; align: Align } {
  const [side, align] = placement.split('-') as [Side, Align | undefined]
  return { side, align: align ?? 'center' }
}

function joinPlacement(side: Side, align: Align): Placement {
  return (align === 'center' ? side : `${side}-${align}`) as Placement
}

/** Free space between the anchor and the viewport edge on each side. */
function spaceOn(side: Side, anchor: Rect, viewport: Size, offset: number, padding: number) {
  switch (side) {
    case 'top':
      return anchor.top - offset - padding
    case 'bottom':
      return viewport.height - (anchor.top + anchor.height) - offset - padding
    case 'left':
      return anchor.left - offset - padding
    case 'right':
      return viewport.width - (anchor.left + anchor.width) - offset - padding
  }
}

function clamp(value: number, min: number, max: number) {
  // When the element is larger than the room, pin it to the start edge.
  if (max < min) return min
  return Math.min(Math.max(value, min), max)
}

/**
 * Place a floating element next to its anchor, inside the viewport.
 *
 * - Flip: when the preferred side has no room for the element and the
 *   opposite side has more, use the opposite side.
 * - Shift: slide along the cross axis (and the main axis as a last resort)
 *   so the element never leaves the viewport minus `padding`.
 * - Size: report the room on the chosen side so the panel can cap its
 *   height and scroll instead of overflowing.
 */
export function computePosition({
  anchor,
  floating,
  viewport,
  placement,
  offset,
  padding,
}: PositionInput): PositionResult {
  const parsed = parsePlacement(placement)
  let side = parsed.side
  const { align } = parsed
  const vertical = side === 'top' || side === 'bottom'
  const needed = vertical ? floating.height : floating.width

  const preferredSpace = spaceOn(side, anchor, viewport, offset, padding)
  const oppositeSpace = spaceOn(OPPOSITE[side], anchor, viewport, offset, padding)
  if (preferredSpace < needed && oppositeSpace > preferredSpace) {
    side = OPPOSITE[side]
  }

  // The panel caps itself to the room on the chosen side (maxHeight /
  // maxWidth below), so place it by that capped size, not the natural one.
  const sideSpace = Math.max(0, spaceOn(side, anchor, viewport, offset, padding))
  const fullHeight = Math.max(0, viewport.height - padding * 2)
  const fullWidth = Math.max(0, viewport.width - padding * 2)
  const isVertical = side === 'top' || side === 'bottom'
  const height = Math.min(floating.height, isVertical ? sideSpace : fullHeight)
  const width = Math.min(floating.width, isVertical ? fullWidth : sideSpace)

  let top: number
  let left: number

  if (isVertical) {
    top = side === 'bottom' ? anchor.top + anchor.height + offset : anchor.top - offset - height
    if (align === 'start') left = anchor.left
    else if (align === 'end') left = anchor.left + anchor.width - width
    else left = anchor.left + anchor.width / 2 - width / 2
  } else {
    left = side === 'right' ? anchor.left + anchor.width + offset : anchor.left - offset - width
    if (align === 'start') top = anchor.top
    else if (align === 'end') top = anchor.top + anchor.height - height
    else top = anchor.top + anchor.height / 2 - height / 2
  }

  left = clamp(left, padding, viewport.width - width - padding)
  top = clamp(top, padding, viewport.height - height - padding)

  return {
    top: Math.round(top),
    left: Math.round(left),
    placement: joinPlacement(side, align),
    maxHeight: Math.floor(isVertical ? sideSpace : fullHeight),
    maxWidth: Math.floor(isVertical ? fullWidth : sideSpace),
  }
}
