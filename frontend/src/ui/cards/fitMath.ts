/**
 * Pure sizing math for FitText. Kept free of the DOM so the search is unit
 * tested; FitText supplies a `fits` predicate that measures the real box.
 */

/** Smallest font size FitText steps down to, in CSS pixels. Text this small
 * is not legible, but it is complete: a card never hides or cuts text, and
 * players can enlarge a card to read it. Only the thumbnail sizes (cards
 * 16 to 36px wide) get near it. */
export const FIT_MIN_PX = 0.5

/** Search steps: after 8 halvings the scale is within 0.4% of the largest
 * one that fits, finer than a pixel on any card size. */
export const FIT_STEPS = 8

/** Layout sizes of a text box, as the DOM reports them. */
export interface BoxMetrics {
  scrollWidth: number
  scrollHeight: number
  clientWidth: number
  clientHeight: number
}

/** Position of the text inside its box (offsetLeft/offsetTop of the inner
 * element, relative to the positioned box). */
export interface ContentOffset {
  left: number
  top: number
}

/**
 * True when the content of a box fits inside it on all four sides. Scroll
 * sizes only see overflow past the end and bottom edges; content centred or
 * end-aligned in a flex box overflows the start and top edges too, which
 * shows as a negative offset of the inner element.
 */
export function fitsBox(m: BoxMetrics, content: ContentOffset = { left: 0, top: 0 }): boolean {
  return (
    m.scrollWidth <= m.clientWidth &&
    m.scrollHeight <= m.clientHeight &&
    content.left >= 0 &&
    content.top >= 0
  )
}

/** True when a box has no layout size yet (unmounted, display: none, or a
 * test DOM without layout), so measuring it would mean nothing. */
export function isUnmeasured(m: BoxMetrics): boolean {
  return m.clientWidth === 0 && m.clientHeight === 0
}

/** Lowest scale allowed for a box whose CSS font size is `basePx`. */
export function minScaleFor(basePx: number, minPx: number = FIT_MIN_PX): number {
  if (!(basePx > 0)) return 1
  return Math.min(1, Math.max(0, minPx / basePx))
}

/**
 * Largest scale in [minScale, 1] for which `fits(scale)` holds, assuming
 * fitting is monotonic (smaller text never fits worse). Returns 1 without
 * searching when the text already fits, and minScale when even that does
 * not fit (the caller reports the overflow).
 */
export function searchFitScale(
  fits: (scale: number) => boolean,
  minScale: number,
  steps: number = FIT_STEPS,
): number {
  if (fits(1)) return 1
  if (minScale >= 1 || !fits(minScale)) return minScale
  let lo = minScale
  let hi = 1
  for (let i = 0; i < steps; i++) {
    const mid = (lo + hi) / 2
    if (fits(mid)) lo = mid
    else hi = mid
  }
  // Floor to 4 decimals so repeated runs settle on the same value.
  return Math.floor(lo * 10_000) / 10_000
}

/** A rectangle in viewport pixels (a DOMRect subset). */
export interface Rect {
  left: number
  top: number
  right: number
  bottom: number
}

/** Sub-pixel slack for rendered-rect comparisons. */
export const RECT_EPSILON = 0.25

/**
 * True when `inner` lies inside `outer`, within `epsilon` pixels. FitText
 * compares the rendered text with its box this way, which catches the
 * sub-pixel overflow that whole-pixel scroll sizes round away.
 */
export function rectInside(inner: Rect, outer: Rect, epsilon: number = RECT_EPSILON): boolean {
  return (
    inner.left >= outer.left - epsilon &&
    inner.top >= outer.top - epsilon &&
    inner.right <= outer.right + epsilon &&
    inner.bottom <= outer.bottom + epsilon
  )
}
