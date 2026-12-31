import { describe, expect, it } from 'vitest'
import {
  canPan,
  clampView,
  clearCorner,
  fitScale,
  fitView,
  NO_INSETS,
  panBy,
  pinchView,
  revealRect,
  type StageBounds,
  scaleLimits,
  wheelZoomFactor,
  zoomAt,
  zoomLevel,
  zoomTo,
} from '../stageMath'

function bounds(over: Partial<StageBounds> = {}): StageBounds {
  return {
    viewport: { width: 800, height: 600 },
    content: { width: 1000, height: 500 },
    insets: NO_INSETS,
    maxFitScale: 1,
    maxZoom: 3,
    ...over,
  }
}

describe('fitScale', () => {
  it('shrinks content that is larger than the viewport', () => {
    expect(fitScale(bounds())).toBeCloseTo(0.8)
  })

  it('never enlarges past maxFitScale', () => {
    const b = bounds({ content: { width: 400, height: 300 } })
    expect(fitScale(b)).toBe(1)
    expect(fitScale({ ...b, maxFitScale: 1.5 })).toBeCloseTo(1.5)
  })

  it('keeps the insets clear', () => {
    const b = bounds({ insets: { top: 0, right: 0, bottom: 100, left: 0 } })
    // Height room 500 for 500 of content, width 800 for 1000: width wins.
    expect(fitScale(b)).toBeCloseTo(0.8)
    const tall = bounds({
      content: { width: 400, height: 600 },
      insets: { top: 0, right: 0, bottom: 100, left: 0 },
    })
    expect(fitScale(tall)).toBeCloseTo(500 / 600)
  })

  it('falls back to 1 before the content is measured', () => {
    expect(fitScale(bounds({ content: { width: 0, height: 0 } }))).toBe(1)
  })
})

describe('fitView', () => {
  it('centers the scaled content in the room', () => {
    const v = fitView(bounds())
    expect(v.scale).toBeCloseTo(0.8)
    expect(v.x).toBeCloseTo(0)
    // 500 * 0.8 = 400 tall in 600: 100 above and below.
    expect(v.y).toBeCloseTo(100)
  })

  it('centers in the room left by the insets', () => {
    const v = fitView(
      bounds({
        content: { width: 400, height: 200 },
        insets: { top: 0, right: 0, bottom: 200, left: 0 },
      }),
    )
    expect(v.scale).toBe(1)
    expect(v.y).toBeCloseTo(100)
  })
})

describe('clearCorner', () => {
  const box = { width: 120, height: 40 }

  it('clears below the box when the content is limited by height', () => {
    // 1000x200 content in 800x600: width-limited, room above and below.
    const b = bounds({ content: { width: 1000, height: 200 } })
    expect(clearCorner(b, 'top-start', box)).toEqual({ top: 40, right: 0, bottom: 0, left: 0 })
  })

  it('clears beside the box when that keeps a larger fit', () => {
    // 400x600 content in 800x600: height-limited, room at the sides.
    const b = bounds({ content: { width: 400, height: 600 } })
    expect(clearCorner(b, 'top-start', box)).toEqual({ top: 0, right: 0, bottom: 0, left: 120 })
    expect(clearCorner(b, 'bottom-end', box)).toEqual({ top: 0, right: 120, bottom: 0, left: 0 })
  })

  it('keeps larger insets the game already set', () => {
    const b = bounds({
      content: { width: 1000, height: 200 },
      insets: { top: 60, right: 0, bottom: 10, left: 0 },
    })
    expect(clearCorner(b, 'top-start', box).top).toBe(60)
  })

  it('leaves the insets alone before the box is measured', () => {
    const b = bounds()
    expect(clearCorner(b, 'top-start', { width: 0, height: 0 })).toBe(b.insets)
  })
})

describe('clampView', () => {
  it('keeps the scale between fit and fit x maxZoom', () => {
    const b = bounds()
    expect(scaleLimits(b)).toEqual({ min: fitScale(b), max: fitScale(b) * 3 })
    expect(clampView({ scale: 0.1, x: 0, y: 0 }, b).scale).toBeCloseTo(0.8)
    expect(clampView({ scale: 10, x: 0, y: 0 }, b).scale).toBeCloseTo(2.4)
  })

  it('stops panning at the content edges', () => {
    const b = bounds()
    const v = clampView({ scale: 2, x: 500, y: -5000 }, b)
    expect(v.x).toBe(0)
    // 500 * 2 = 1000 tall in 600: lowest y is -400.
    expect(v.y).toBe(-400)
  })
})

describe('zoomAt', () => {
  it('keeps the point under the cursor still', () => {
    const b = bounds()
    const start = fitView(b)
    const at = { x: 300, y: 250 }
    const contentX = (at.x - start.x) / start.scale
    const contentY = (at.y - start.y) / start.scale
    const v = zoomAt(start, 2, at, b)
    expect(v.scale).toBeCloseTo(1.6)
    expect(v.x + contentX * v.scale).toBeCloseTo(at.x)
    expect(v.y + contentY * v.scale).toBeCloseTo(at.y)
  })

  it('zooms relative to fit with zoomTo', () => {
    const b = bounds()
    const v = zoomTo(fitView(b), 2, b)
    expect(zoomLevel(v, b)).toBeCloseTo(2)
  })
})

describe('panBy and canPan', () => {
  it('does not pan at fit', () => {
    const b = bounds()
    const fit = fitView(b)
    expect(canPan(fit, b)).toBe(false)
    expect(panBy(fit, 100, 100, b)).toEqual(fit)
  })

  it('pans when zoomed in', () => {
    const b = bounds()
    const zoomed = zoomTo(fitView(b), 2, b)
    expect(canPan(zoomed, b)).toBe(true)
    const moved = panBy(zoomed, -50, -20, b)
    expect(moved.x).toBeCloseTo(zoomed.x - 50)
    expect(moved.y).toBeCloseTo(zoomed.y - 20)
  })
})

describe('pinchView', () => {
  it('scales by the finger distance and follows the midpoint', () => {
    const b = bounds()
    const start = fitView(b)
    const mid = { x: 400, y: 300 }
    const v = pinchView(start, mid, 100, { x: 420, y: 300 }, 200, b)
    expect(v.scale).toBeCloseTo(start.scale * 2)
    const zoomedOnly = zoomAt(start, 2, mid, b)
    expect(v.x).toBeCloseTo(zoomedOnly.x + 20)
  })
})

describe('revealRect', () => {
  it('pans the least to show a hidden rectangle', () => {
    const b = bounds()
    const v = { scale: 2, x: 0, y: 0 }
    // Content x 450..470 shows at 900..940, past the 800 viewport.
    const r = revealRect(v, { x: 450, y: 10, width: 20, height: 20 }, b, 8)
    expect(r.x).toBeCloseTo(800 - 8 - 940)
    expect(r.y).toBe(0)
  })

  it('leaves a visible rectangle alone', () => {
    const b = bounds()
    const v = { scale: 2, x: 0, y: 0 }
    expect(revealRect(v, { x: 10, y: 10, width: 20, height: 20 }, b)).toBe(v)
  })
})

describe('wheelZoomFactor', () => {
  it('zooms in on negative deltas and out on positive ones', () => {
    expect(wheelZoomFactor(-10, 0)).toBeGreaterThan(1)
    expect(wheelZoomFactor(10, 0)).toBeLessThan(1)
  })

  it('caps a single coarse wheel step', () => {
    expect(wheelZoomFactor(-30, 1)).toBeCloseTo(Math.exp(1))
  })
})
