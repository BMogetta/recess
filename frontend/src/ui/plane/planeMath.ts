// Pure math for a plane drawn in perspective (the tilted game table). A
// plane is a layout box whose transform may include perspective; its local
// coordinates are CSS pixels of the untransformed box, its screen
// coordinates are viewport (client) pixels. Any such projection of a flat
// box is a homography, so four corner correspondences describe it exactly.

export interface Point {
  x: number
  y: number
}

export interface Size {
  width: number
  height: number
}

/** Axis-aligned rectangle, in local or screen pixels. */
export interface Rect {
  x: number
  y: number
  width: number
  height: number
}

/** A screen-space box as getBoundingClientRect returns it. */
export interface ScreenBox {
  left: number
  top: number
  width: number
  height: number
}

/** Screen positions of the box corners: top-left, top-right, bottom-right, bottom-left. */
export type Quad = readonly [Point, Point, Point, Point]

/** Row-major 3x3 matrix. */
type Mat3 = readonly [number, number, number, number, number, number, number, number, number]

export interface Plane {
  /** Local point to screen point. */
  toScreen: (p: Point) => Point
  /** Screen point to the local point that projects onto it. */
  toLocal: (p: Point) => Point
  /**
   * Local rectangle of an element lying on the plane, from its screen
   * bounding box. Exact for an element that is not rotated within the plane.
   */
  rectToLocal: (box: ScreenBox) => Rect
  /** Screen pixels per local pixel along x, at a local point. */
  scaleAt: (p: Point) => number
}

function apply(m: Mat3, p: Point): Point {
  const w = m[6] * p.x + m[7] * p.y + m[8]
  return {
    x: (m[0] * p.x + m[1] * p.y + m[2]) / w,
    y: (m[3] * p.x + m[4] * p.y + m[5]) / w,
  }
}

function invert(m: Mat3): Mat3 | null {
  const [a, b, c, d, e, f, g, h, i] = m
  const A = e * i - f * h
  const B = -(d * i - f * g)
  const C = d * h - e * g
  const det = a * A + b * B + c * C
  if (!Number.isFinite(det) || Math.abs(det) < 1e-12) return null
  return [
    A / det,
    -(b * i - c * h) / det,
    (b * f - c * e) / det,
    B / det,
    (a * i - c * g) / det,
    -(a * f - c * d) / det,
    C / det,
    -(a * h - b * g) / det,
    (a * e - b * d) / det,
  ]
}

function quadArea(q: Quad): number {
  let sum = 0
  for (let i = 0; i < 4; i++) {
    const a = q[i]
    const b = q[(i + 1) % 4]
    sum += a.x * b.y - b.x * a.y
  }
  return Math.abs(sum) / 2
}

/**
 * The plane whose local box of `size` projects onto `quad`. Null when the
 * quad is degenerate (no layout, a box seen edge-on).
 */
export function planeFromQuad(size: Size, quad: Quad): Plane | null {
  if (size.width <= 0 || size.height <= 0 || quadArea(quad) < 1) return null
  const [p0, p1, p2, p3] = quad
  // Unit square to quad (Heckbert, "Fundamentals of Texture Mapping").
  const dx1 = p1.x - p2.x
  const dx2 = p3.x - p2.x
  const dx3 = p0.x - p1.x + p2.x - p3.x
  const dy1 = p1.y - p2.y
  const dy2 = p3.y - p2.y
  const dy3 = p0.y - p1.y + p2.y - p3.y
  const det = dx1 * dy2 - dx2 * dy1
  if (Math.abs(det) < 1e-12) return null
  const g = (dx3 * dy2 - dx2 * dy3) / det
  const h = (dx1 * dy3 - dx3 * dy1) / det
  const sx = 1 / size.width
  const sy = 1 / size.height
  // Square map times scale(1 / width, 1 / height): local pixels in.
  const m: Mat3 = [
    (p1.x - p0.x + g * p1.x) * sx,
    (p3.x - p0.x + h * p3.x) * sy,
    p0.x,
    (p1.y - p0.y + g * p1.y) * sx,
    (p3.y - p0.y + h * p3.y) * sy,
    p0.y,
    g * sx,
    h * sy,
    1,
  ]
  const inv = invert(m)
  if (!inv) return null
  const toScreen = (p: Point) => apply(m, p)
  const toLocal = (p: Point) => apply(inv, p)
  return {
    toScreen,
    toLocal,
    rectToLocal: box => {
      const left = box.left
      const right = box.left + box.width
      const top = box.top
      const bottom = box.top + box.height
      const cx = left + box.width / 2
      // Horizontal lines stay horizontal under a tilt about the x axis, so
      // the box's top and bottom are the element's top and bottom edges.
      const y0 = toLocal({ x: cx, y: top }).y
      const y1 = toLocal({ x: cx, y: bottom }).y
      // Each side touches the box at one end only (the near, wider edge, or
      // for an element off to one side, the edge that leans out). Mapped
      // back, that end lands on the element's side and the other end lands
      // outside it, so the inner value of the two is the side.
      const x0 = Math.max(toLocal({ x: left, y: top }).x, toLocal({ x: left, y: bottom }).x)
      const x1 = Math.min(toLocal({ x: right, y: top }).x, toLocal({ x: right, y: bottom }).x)
      return {
        x: Math.min(x0, x1),
        y: Math.min(y0, y1),
        width: Math.abs(x1 - x0),
        height: Math.abs(y1 - y0),
      }
    },
    scaleAt: p => {
      const a = toScreen(p)
      const b = toScreen({ x: p.x + 1, y: p.y })
      return Math.hypot(b.x - a.x, b.y - a.y)
    },
  }
}

/**
 * A screen point in the local pixels of an element on the plane, counted
 * from the element's top-left corner (a board stage viewport, for pointer
 * positions).
 */
export function pointInBox(plane: Plane, box: ScreenBox, p: Point): Point {
  const r = plane.rectToLocal(box)
  const q = plane.toLocal(p)
  return { x: q.x - r.x, y: q.y - r.y }
}

/**
 * Offset that moves an element on the plane so its centre shows at a screen
 * point, in the element's own transform space (`unit` local pixels per own
 * pixel, for example a zoomed board stage in between), and the screen scale
 * of one own pixel once there. A card flight starts from that offset.
 */
export function offsetToScreenPoint(
  plane: Plane,
  box: ScreenBox,
  ownWidth: number,
  target: Point,
): { x: number; y: number; scale: number } {
  const r = plane.rectToLocal(box)
  const unit = ownWidth > 0 && r.width > 0 ? r.width / ownWidth : 1
  const to = plane.toLocal(target)
  return {
    x: (to.x - (r.x + r.width / 2)) / unit,
    y: (to.y - (r.y + r.height / 2)) / unit,
    scale: unit * plane.scaleAt(to),
  }
}

/** A CSS tilt: `perspective(P) rotateX(angle)` around a transform origin. */
export interface Tilt {
  /** rotateX angle in degrees; positive leans the top away. */
  angle: number
  /** Perspective distance in pixels. */
  perspective: number
  /** Transform origin, in local pixels. */
  origin: Point
  /** Vanishing point of the perspective, in local pixels; the origin by default. */
  eye?: Point
}

/**
 * Screen offset of a local point under a tilt, the box laid out at (0, 0).
 * Mirrors CSS: rotateX(a) maps (y, z) to (y cos a, y sin a), z toward the
 * viewer; the perspective divides by w = 1 - z / P around the eye.
 */
export function tiltPoint(t: Tilt, p: Point): Point {
  const a = (t.angle * Math.PI) / 180
  const eye = t.eye ?? t.origin
  const y = p.y - t.origin.y
  const ry = t.origin.y + y * Math.cos(a)
  const z = y * Math.sin(a)
  const w = 1 - z / t.perspective
  return {
    x: eye.x + (p.x - eye.x) / w,
    y: eye.y + (ry - eye.y) / w,
  }
}

/** Screen corners of a local box under a tilt (top-left first, clockwise). */
export function tiltQuad(t: Tilt, size: Size, at: Point = { x: 0, y: 0 }): Quad {
  const corner = (x: number, y: number) => {
    const p = tiltPoint(t, { x, y })
    return { x: p.x + at.x, y: p.y + at.y }
  }
  return [
    corner(0, 0),
    corner(size.width, 0),
    corner(size.width, size.height),
    corner(0, size.height),
  ]
}
