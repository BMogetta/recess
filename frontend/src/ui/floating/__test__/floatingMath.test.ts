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

  it('opens toward the larger half of the viewport', () => {
    expect(placePanel({ ...button, x: 10, y: 10 }, VIEWPORT, 8)).toEqual({
      alignEnd: false,
      above: false,
      maxHeight: 800 - 50 - 16,
    })
    expect(placePanel({ ...button, x: 950, y: 750 }, VIEWPORT, 8)).toEqual({
      alignEnd: true,
      above: true,
      maxHeight: 750 - 16,
    })
  })

  it('never reports a negative height', () => {
    expect(placePanel({ ...button, x: 0, y: 0 }, { width: 40, height: 40 }, 8).maxHeight).toBe(0)
  })
})
