import { describe, expect, it } from 'vitest'
import { panBy, type StageBounds, type StageView, zoomAt } from '@/ui/stage/stageMath'
import {
  offsetToScreenPoint,
  type Plane,
  type Point,
  planeFromQuad,
  pointInBox,
  type Tilt,
  tiltPoint,
  tiltQuad,
} from '../planeMath'

// The table plane as preferences.css tilts it: 20 degrees around the near
// (bottom) edge, perspective about 2.9 plane heights (2.5 heights of the
// taller table container), eye half a plane above the far edge. The plane box is laid out at (40, 90) on the page.
const SIZE = { width: 1000, height: 600 }
const AT = { x: 40, y: 90 }
const TILT: Tilt = {
  angle: 20,
  perspective: 1750,
  origin: { x: 500, y: 600 },
  eye: { x: 500, y: 600 - 1.5 * 600 },
}

function screenOf(p: Point): Point {
  const q = tiltPoint(TILT, p)
  return { x: q.x + AT.x, y: q.y + AT.y }
}

function tilted(): Plane {
  const plane = planeFromQuad(SIZE, tiltQuad(TILT, SIZE, AT))
  if (!plane) throw new Error('degenerate plane')
  return plane
}

/** Screen bounding box of a local rect drawn on the tilted plane. */
function projectedBox(r: { x: number; y: number; width: number; height: number }) {
  const pts = [
    screenOf({ x: r.x, y: r.y }),
    screenOf({ x: r.x + r.width, y: r.y }),
    screenOf({ x: r.x + r.width, y: r.y + r.height }),
    screenOf({ x: r.x, y: r.y + r.height }),
  ]
  const left = Math.min(...pts.map(p => p.x))
  const top = Math.min(...pts.map(p => p.y))
  return {
    left,
    top,
    width: Math.max(...pts.map(p => p.x)) - left,
    height: Math.max(...pts.map(p => p.y)) - top,
  }
}

function expectPoint(actual: Point, expected: Point, digits = 6) {
  expect(actual.x).toBeCloseTo(expected.x, digits)
  expect(actual.y).toBeCloseTo(expected.y, digits)
}

describe('tiltPoint', () => {
  it('keeps the near edge in place and narrows the far edge without dropping it', () => {
    const quad = tiltQuad(TILT, SIZE)
    expectPoint(quad[3], { x: 0, y: 600 })
    expectPoint(quad[2], { x: 1000, y: 600 })
    const farWidth = quad[1].x - quad[0].x
    expect(farWidth).toBeGreaterThan(850)
    expect(farWidth).toBeLessThan(950)
    // The eye above the plane keeps the far edge close to the flat top.
    expect(Math.abs(quad[0].y)).toBeLessThan(15)
  })
})

describe('planeFromQuad', () => {
  it('is a plain offset for a flat box', () => {
    const plane = planeFromQuad(SIZE, [
      { x: 40, y: 90 },
      { x: 1040, y: 90 },
      { x: 1040, y: 690 },
      { x: 40, y: 690 },
    ])
    expectPoint(plane?.toLocal({ x: 140, y: 190 }) ?? { x: 0, y: 0 }, { x: 100, y: 100 })
    expect(plane?.scaleAt({ x: 10, y: 10 })).toBeCloseTo(1, 9)
  })

  it('maps every point of the plane exactly as the CSS tilt draws it', () => {
    const plane = tilted()
    for (const p of [
      { x: 0, y: 0 },
      { x: 500, y: 300 },
      { x: 123, y: 456 },
      { x: 987, y: 12 },
      { x: 333, y: 599 },
    ]) {
      expectPoint(plane.toScreen(p), screenOf(p))
      expectPoint(plane.toLocal(screenOf(p)), p)
    }
  })

  it('is null without layout', () => {
    const zero = { x: 0, y: 0 }
    expect(planeFromQuad(SIZE, [zero, zero, zero, zero])).toBeNull()
    expect(planeFromQuad({ width: 0, height: 0 }, tiltQuad(TILT, SIZE))).toBeNull()
  })
})

describe('rectToLocal', () => {
  it.each([
    ['centred', { x: 400, y: 200, width: 200, height: 140 }],
    ['far left', { x: 10, y: 20, width: 120, height: 168 }],
    ['far right', { x: 850, y: 40, width: 120, height: 168 }],
    ['near right', { x: 820, y: 420, width: 150, height: 170 }],
  ])('recovers a %s element from its screen box', (_, rect) => {
    const r = tilted().rectToLocal(projectedBox(rect))
    expect(r.x).toBeCloseTo(rect.x, 6)
    expect(r.y).toBeCloseTo(rect.y, 6)
    expect(r.width).toBeCloseTo(rect.width, 6)
    expect(r.height).toBeCloseTo(rect.height, 6)
  })
})

describe('card flights on the tilted plane', () => {
  it('starts the flight exactly over its source, in a zoomed space', () => {
    const plane = tilted()
    // A card 80px wide in its own space, inside a board stage at 1.5x: 120
    // plane pixels wide, its centre at (500, 250).
    const unit = 1.5
    const card = { x: 440, y: 166, width: 120, height: 168 }
    // Source: the centre of a hand card below the table, off the plane.
    const source = { x: 300, y: 780 }
    const off = offsetToScreenPoint(plane, projectedBox(card), 80, source)
    const start = {
      x: card.x + card.width / 2 + off.x * unit,
      y: card.y + card.height / 2 + off.y * unit,
    }
    expectPoint(plane.toScreen(start), source)
    // One own pixel shows at the plane's local scale times the zoom.
    expect(off.scale).toBeCloseTo(unit * plane.scaleAt(start), 9)
  })

  it('needs no offset for a card already over its target', () => {
    const plane = tilted()
    const card = { x: 200, y: 100, width: 90, height: 126 }
    const centre = screenOf({ x: 245, y: 163 })
    const off = offsetToScreenPoint(plane, projectedBox(card), 90, centre)
    expect(off.x).toBeCloseTo(0, 6)
    expect(off.y).toBeCloseTo(0, 6)
  })
})

describe('board stage on the tilted plane', () => {
  // A stage viewport on the felt, at local (60, 120), 880x420.
  const vp = { x: 60, y: 120, width: 880, height: 420 }
  const bounds: StageBounds = {
    viewport: { width: vp.width, height: vp.height },
    content: { width: 1000, height: 500 },
    insets: { top: 0, right: 0, bottom: 0, left: 0 },
    maxFitScale: 1,
    maxZoom: 3,
  }
  /** Screen position of a content point under a view. */
  const screenOfContent = (plane: Plane, view: StageView, c: Point) =>
    plane.toScreen({ x: vp.x + view.x + c.x * view.scale, y: vp.y + view.y + c.y * view.scale })

  it('zooms around the cursor: the content point under it stays under it', () => {
    const plane = tilted()
    const box = projectedBox(vp)
    const view: StageView = { scale: 0.84, x: 20, y: 0 }
    const cursor = screenOf({ x: 700, y: 200 })
    const at = pointInBox(plane, box, cursor)
    const under = { x: (at.x - view.x) / view.scale, y: (at.y - view.y) / view.scale }
    const zoomed = zoomAt(view, 1.25, at, bounds)
    expect(zoomed.scale).toBeGreaterThan(view.scale)
    expectPoint(screenOfContent(plane, zoomed, under), cursor)
  })

  it('pans with the pointer: the grabbed point follows it', () => {
    const plane = tilted()
    const box = projectedBox(vp)
    const view: StageView = { scale: 1.6, x: -300, y: -200 }
    const from = screenOf({ x: 400, y: 300 })
    const to = screenOf({ x: 520, y: 220 })
    const a = pointInBox(plane, box, from)
    const b = pointInBox(plane, box, to)
    const grabbed = { x: (a.x - view.x) / view.scale, y: (a.y - view.y) / view.scale }
    const panned = panBy(view, b.x - a.x, b.y - a.y, bounds)
    expectPoint(screenOfContent(plane, panned, grabbed), to)
  })
})
