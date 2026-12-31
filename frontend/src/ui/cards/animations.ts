import type { Transition, Variants } from 'motion/react'

// ---------------------------------------------------------------------------
// Springs. Cards are physical objects: fast to start, soft to settle, no
// bouncy overshoot on position. Rotation and lift use a slightly stiffer
// spring so hover feedback feels immediate.
// ---------------------------------------------------------------------------

/** Card travelling between zones (hand -> table, deck -> hand, ...). */
export const flightSpring: Transition = {
  type: 'spring',
  stiffness: 190,
  damping: 25,
  mass: 1,
}

/** Pose changes inside a zone: hover lift, selection, fan reflow. */
export const poseSpring: Transition = {
  type: 'spring',
  stiffness: 420,
  damping: 32,
  mass: 0.7,
}

/** Siblings sliding to close or open a gap. */
export const reflowSpring: Transition = {
  type: 'spring',
  stiffness: 340,
  damping: 32,
}

/** Kept for existing consumers; same feel as the pose spring. */
export const springTransition: Transition = poseSpring

// ---------------------------------------------------------------------------
// Flip
// ---------------------------------------------------------------------------

export const flipVariants: Variants = {
  faceUp: { rotateY: 0 },
  faceDown: { rotateY: 180 },
}

/** Softer flight for cards drawn from a deck, so the pickup is visible. */
export const drawSpring: Transition = {
  type: 'spring',
  stiffness: 120,
  damping: 20,
  mass: 1,
}

export const flipTransition: Transition = {
  type: 'spring',
  stiffness: 170,
  damping: 21,
  mass: 0.8,
}

// ---------------------------------------------------------------------------
// Lift (hover) for standalone cards
// ---------------------------------------------------------------------------

export const liftWhileHover = {
  y: -10,
  scale: 1.04,
  transition: poseSpring,
}

// ---------------------------------------------------------------------------
// Geometry helpers
// ---------------------------------------------------------------------------

export interface Point {
  x: number
  y: number
}

export function rectCenter(
  rect: DOMRect | { left: number; top: number; width: number; height: number },
): Point {
  return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 }
}

/** Offset from the center of `from` to the center of `to`. */
export function centerDelta(
  from: { left: number; top: number; width: number; height: number },
  to: { left: number; top: number; width: number; height: number },
): Point {
  const a = rectCenter(from)
  const b = rectCenter(to)
  return { x: b.x - a.x, y: b.y - a.y }
}

/**
 * Offset that moves `sourceEl` onto `targetEl`. With no target the card
 * leaves upward off-screen.
 */
export function getFlyOutTarget(
  sourceEl: HTMLElement,
  targetEl: HTMLElement | null | undefined,
): Point {
  if (!targetEl) {
    return { x: 0, y: -window.innerHeight }
  }
  return centerDelta(sourceEl.getBoundingClientRect(), targetEl.getBoundingClientRect())
}

/**
 * Deterministic small tilt for a card resting on a pile, so a heap looks
 * hand-placed but never reshuffles between renders.
 */
export function seededTilt(id: string, max = 7): number {
  let h = 2_166_136_261
  for (let i = 0; i < id.length; i++) {
    h ^= id.charCodeAt(i)
    h = Math.imul(h, 16_777_619)
  }
  const unit = ((h >>> 0) % 1000) / 999
  return Math.round((unit * 2 - 1) * max * 10) / 10
}

export interface FanPose {
  rotate: number
  y: number
}

/**
 * Pose of card `index` in a fanned hand of `count` cards: a gentle arc where
 * the outer cards rotate outward and drop slightly.
 */
export function fanPose(index: number, count: number, maxSpread = 28, arc = 3.2): FanPose {
  if (count <= 1) return { rotate: 0, y: 0 }
  const perCard = Math.min(maxSpread / (count - 1), 7)
  const t = index - (count - 1) / 2
  return { rotate: Math.round(t * perCard * 10) / 10, y: Math.round(t * t * arc * 10) / 10 }
}

/**
 * Horizontal distance between consecutive card origins so `count` cards of
 * `cardWidth` fit in `available` px. Never wider than the card plus `gap`,
 * never tighter than `minVisible` px of each card.
 */
export function fanStep(
  count: number,
  available: number,
  cardWidth: number,
  gap = 8,
  minVisible = 28,
): number {
  if (count <= 1) return cardWidth
  const fit = (available - cardWidth) / (count - 1)
  return Math.max(minVisible, Math.min(cardWidth + gap, fit))
}

/**
 * Sideways nudge for neighbours of a hovered card, so the hovered card is
 * readable even in a tight fan.
 */
export function neighbourNudge(
  index: number,
  hovered: number | null,
  step: number,
  cardWidth: number,
): number {
  if (hovered === null || index === hovered) return 0
  const overlap = Math.max(0, cardWidth - step)
  if (overlap < 8) return 0
  const d = index - hovered
  if (Math.abs(d) > 2) return 0
  const strength = Math.min(overlap * 0.45, 34)
  return Math.sign(d) * (strength / Math.abs(d))
}

/** Width, in px, a hovered or focused hand card grows toward. */
export const INSPECT_TARGET_WIDTH = 190
const INSPECT_MIN_SCALE = 1.25
const INSPECT_MAX_SCALE = 1.6

/**
 * Pose of a hand card the player hovers or focuses: it comes upright, lifts
 * off the fan and grows toward the viewer so its text reads. Small cards grow
 * most (up to 1.6x), large ones at least by a quarter. The fan pivot sits
 * below the card, so the growth goes up over the table, never down off the
 * screen; neighbours stay where they are.
 */
export function inspectPose(
  fan: FanPose,
  cardWidth: number,
): { x: number; y: number; rotate: number; scale: number } {
  const width = cardWidth > 0 ? cardWidth : INSPECT_TARGET_WIDTH / INSPECT_MAX_SCALE
  const scale = Math.min(
    INSPECT_MAX_SCALE,
    Math.max(INSPECT_MIN_SCALE, INSPECT_TARGET_WIDTH / width),
  )
  const lift = Math.round(width * 0.2)
  return { x: 0, y: fan.y - lift, rotate: 0, scale }
}

// ---------------------------------------------------------------------------
// Legacy variants (kept for compatibility with existing imports)
// ---------------------------------------------------------------------------

export const flyInVariants: Variants = {
  initial: { opacity: 0, scale: 0.6, y: -40 },
  animate: { opacity: 1, scale: 1, y: 0 },
  exit: { opacity: 0, scale: 0.6, y: 40 },
}

export const dealVariants: Variants = {
  initial: { opacity: 0, scale: 0.8 },
  animate: { opacity: 1, scale: 1 },
  exit: { opacity: 0, scale: 0.8, y: -30 },
}

export const slideInVariants: Variants = {
  initial: { opacity: 0, y: -30, scale: 0.95 },
  animate: { opacity: 1, y: 0, scale: 1 },
  exit: { opacity: 0, y: 20, scale: 0.9 },
}
