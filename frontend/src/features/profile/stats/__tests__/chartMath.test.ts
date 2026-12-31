import { describe, expect, it } from 'vitest'
import { type ChartBox, linePath, niceStep, plotPoints, yOf, yScale } from '../chartMath'

const BOX: ChartBox = { width: 300, height: 120, pad: { top: 10, right: 10, bottom: 20, left: 40 } }

describe('niceStep', () => {
  it('rounds to 1, 2 or 5 times a power of ten', () => {
    expect(niceStep(100, 4)).toBe(50)
    expect(niceStep(37, 4)).toBe(10)
    expect(niceStep(7, 4)).toBe(2)
    expect(niceStep(0, 4)).toBe(1)
  })
})

describe('yScale', () => {
  it('covers every value with bounds on ticks', () => {
    const { min, max, ticks } = yScale([1512, 1590, 1547])
    expect(min).toBeLessThanOrEqual(1512)
    expect(max).toBeGreaterThanOrEqual(1590)
    expect(ticks[0]).toBe(min)
    expect(ticks[ticks.length - 1]).toBe(max)
    expect(ticks.length).toBeGreaterThanOrEqual(2)
  })

  it('handles a negative domain', () => {
    const { min, max, ticks } = yScale([-20, 5])
    expect(min).toBeLessThanOrEqual(-20)
    expect(max).toBeGreaterThanOrEqual(5)
    expect(ticks).toContain(0)
  })

  it('gives a flat series a visible band', () => {
    const { min, max } = yScale([1500, 1500])
    expect(min).toBeLessThan(1500)
    expect(max).toBeGreaterThan(1500)
  })
})

describe('plotPoints and linePath', () => {
  it('spreads points across the inner width and maps min to the bottom', () => {
    const pts = plotPoints([10, 20, 30], BOX, 10, 30)
    expect(pts[0]).toMatchObject({ x: 40, y: 100 })
    expect(pts[2]).toMatchObject({ x: 290, y: 10 })
    expect(pts[1].x).toBe(165)
    expect(linePath(pts)).toBe('M40 100 L165 55 L290 10')
  })

  it('centres a single point', () => {
    const [p] = plotPoints([1500], BOX, 1490, 1510)
    expect(p.x).toBe(165)
    expect(p.y).toBe(55)
  })

  it('returns an empty path without points', () => {
    expect(linePath([])).toBe('')
  })

  it('places grid lines with the same scale', () => {
    expect(yOf(20, BOX, 10, 30)).toBe(55)
  })
})
