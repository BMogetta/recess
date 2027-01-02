import { describe, expect, it } from 'vitest'
import {
  arrowDelta,
  clampRect,
  clampSize,
  KEY_STEP,
  moveRect,
  parseRect,
  placePanel,
  resizeRect,
} from '../floatingMath'

const VIEWPORT = { width: 1000, height: 800 }
const MIN = { width: 200, height: 150 }

describe('clampSize', () => {
  it('keeps a size between the minimum and the viewport', () => {
    expect(clampSize({ width: 100, height: 100 }, VIEWPORT, MIN)).toEqual(MIN)
    expect(clampSize({ width: 2000, height: 900 }, VIEWPORT, MIN)).toEqual(VIEWPORT)
    expect(clampSize({ width: 300, height: 400 }, VIEWPORT, MIN)).toEqual({
      width: 300,
      height: 400,
    })
  })

  it('lets a viewport smaller than the minimum win', () => {
    expect(clampSize({ width: 300, height: 300 }, { width: 180, height: 120 }, MIN)).toEqual({
      width: 180,
      height: 120,
    })
  })
})

describe('clampRect', () => {
  it('moves a window back inside the viewport', () => {
    expect(clampRect({ x: 900, y: 700, width: 300, height: 200 }, VIEWPORT, MIN)).toEqual({
      x: 700,
      y: 600,
      width: 300,
      height: 200,
    })
    expect(clampRect({ x: -50, y: -10, width: 300, height: 200 }, VIEWPORT, MIN)).toEqual({
      x: 0,
      y: 0,
      width: 300,
      height: 200,
    })
  })

  it('shrinks a window larger than the viewport after a resize of the browser', () => {
    expect(
      clampRect({ x: 100, y: 100, width: 800, height: 600 }, { width: 500, height: 400 }, MIN),
    ).toEqual({ x: 0, y: 0, width: 500, height: 400 })
  })

  it('leaves a window already inside alone', () => {
    const rect = { x: 10, y: 20, width: 300, height: 200 }
    expect(clampRect(rect, VIEWPORT, MIN)).toEqual(rect)
  })
})

describe('moveRect', () => {
  it('moves by the delta and stops at the edges', () => {
    const rect = { x: 100, y: 100, width: 300, height: 200 }
    expect(moveRect(rect, 50, -20, VIEWPORT, MIN)).toEqual({ ...rect, x: 150, y: 80 })
    expect(moveRect(rect, 5000, 5000, VIEWPORT, MIN)).toEqual({ ...rect, x: 700, y: 600 })
    expect(moveRect(rect, -5000, -5000, VIEWPORT, MIN)).toEqual({ ...rect, x: 0, y: 0 })
  })
})

describe('resizeRect', () => {
  const rect = { x: 100, y: 100, width: 300, height: 200 }

  it('resizes from the right edge, the bottom edge and the corner', () => {
    expect(resizeRect(rect, 'e', 40, 99, VIEWPORT, MIN)).toEqual({ ...rect, width: 340 })
    expect(resizeRect(rect, 's', 99, 40, VIEWPORT, MIN)).toEqual({ ...rect, height: 240 })
    expect(resizeRect(rect, 'se', 40, 40, VIEWPORT, MIN)).toEqual({
      ...rect,
      width: 340,
      height: 240,
    })
  })

  it('never goes under the minimum size', () => {
    expect(resizeRect(rect, 'se', -1000, -1000, VIEWPORT, MIN)).toEqual({ ...rect, ...MIN })
  })

  it('stops at the viewport edge without moving the window', () => {
    expect(resizeRect(rect, 'se', 5000, 5000, VIEWPORT, MIN)).toEqual({
      ...rect,
      width: 900,
      height: 700,
    })
  })

  it('moves a window at the edge back so the minimum fits', () => {
    const atEdge = { x: 900, y: 100, width: 100, height: 200 }
    expect(resizeRect(atEdge, 'e', 0, 0, VIEWPORT, MIN)).toEqual({ ...atEdge, x: 800, width: 200 })
  })
})

describe('arrowDelta', () => {
  it('maps arrows to steps and ignores other keys', () => {
    expect(arrowDelta('ArrowLeft')).toEqual([-KEY_STEP, 0])
    expect(arrowDelta('ArrowRight')).toEqual([KEY_STEP, 0])
    expect(arrowDelta('ArrowUp')).toEqual([0, -KEY_STEP])
    expect(arrowDelta('ArrowDown', 4)).toEqual([0, 4])
    expect(arrowDelta('Enter')).toBeNull()
  })
})

describe('parseRect', () => {
  it('reads a stored rect and refuses anything else', () => {
    expect(parseRect({ x: 1, y: 2, width: 3, height: 4 })).toEqual({
      x: 1,
      y: 2,
      width: 3,
      height: 4,
    })
    expect(parseRect(null)).toBeNull()
    expect(parseRect('rect')).toBeNull()
    expect(parseRect({ x: 1, y: 2, width: 3 })).toBeNull()
    expect(parseRect({ x: 1, y: 2, width: 0, height: 4 })).toBeNull()
    expect(parseRect({ x: Number.NaN, y: 2, width: 3, height: 4 })).toBeNull()
  })
})

describe('placePanel', () => {
  const button = { width: 40, height: 40 }

  it('opens below and to the right from the top-left quarter', () => {
    expect(placePanel({ ...button, x: 10, y: 10 }, VIEWPORT, 8, 300)).toEqual({
      x: 10,
      width: 300,
      top: 58,
      maxHeight: 800 - 58 - 8,
    })
  })

  it('opens above and to the left from the bottom-right quarter', () => {
    expect(placePanel({ ...button, x: 950, y: 750 }, VIEWPORT, 8, 300)).toEqual({
      x: 690,
      width: 300,
      bottom: 58,
      maxHeight: 750 - 16,
    })
  })

  it('stays inside a narrow viewport', () => {
    const narrow = { width: 390, height: 800 }
    const placed = placePanel({ ...button, x: 200, y: 10 }, narrow, 8, 512)
    expect(placed.width).toBe(374)
    expect(placed.x).toBe(8)
  })

  it('never reports a negative size', () => {
    const placed = placePanel({ ...button, x: 0, y: 0 }, { width: 10, height: 40 }, 8, 300)
    expect(placed.width).toBe(0)
    expect(placed.maxHeight).toBe(0)
  })
})
