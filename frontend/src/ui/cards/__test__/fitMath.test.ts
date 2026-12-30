import { describe, expect, it } from 'vitest'
import {
  FIT_MIN_PX,
  fitsBox,
  isUnmeasured,
  minScaleFor,
  rectInside,
  searchFitScale,
} from '../fitMath'

describe('fitsBox', () => {
  it('needs the content to fit in both directions', () => {
    expect(fitsBox({ scrollWidth: 10, scrollHeight: 10, clientWidth: 10, clientHeight: 10 })).toBe(
      true,
    )
    expect(fitsBox({ scrollWidth: 11, scrollHeight: 10, clientWidth: 10, clientHeight: 10 })).toBe(
      false,
    )
    expect(fitsBox({ scrollWidth: 10, scrollHeight: 11, clientWidth: 10, clientHeight: 10 })).toBe(
      false,
    )
  })

  it('catches overflow past the start or top edge, which scroll sizes miss', () => {
    const box = { scrollWidth: 10, scrollHeight: 10, clientWidth: 10, clientHeight: 10 }
    expect(fitsBox(box, { left: 0, top: 0 })).toBe(true)
    expect(fitsBox(box, { left: -3, top: 0 })).toBe(false)
    expect(fitsBox(box, { left: 0, top: -1 })).toBe(false)
  })

  it('treats a box without layout as unmeasured', () => {
    expect(isUnmeasured({ scrollWidth: 0, scrollHeight: 0, clientWidth: 0, clientHeight: 0 })).toBe(
      true,
    )
    expect(isUnmeasured({ scrollWidth: 0, scrollHeight: 0, clientWidth: 4, clientHeight: 0 })).toBe(
      false,
    )
  })
})

describe('minScaleFor', () => {
  it('is the floor size over the CSS size, clamped to 1', () => {
    expect(minScaleFor(10, 1)).toBe(0.1)
    expect(minScaleFor(0.5, 1)).toBe(1)
    expect(minScaleFor(20)).toBe(FIT_MIN_PX / 20)
    expect(minScaleFor(0)).toBe(1)
    expect(minScaleFor(Number.NaN)).toBe(1)
  })
})

describe('searchFitScale', () => {
  it('keeps the full size when it fits', () => {
    let calls = 0
    expect(
      searchFitScale(() => {
        calls++
        return true
      }, 0.1),
    ).toBe(1)
    expect(calls).toBe(1)
  })

  it('finds the largest fitting scale within half a percent', () => {
    // Text fits at 63% of its size or less.
    const scale = searchFitScale(s => s <= 0.63, 0.05)
    expect(scale).toBeLessThanOrEqual(0.63)
    expect(scale).toBeGreaterThan(0.625)
  })

  it('never returns a scale that does not fit', () => {
    for (const limit of [0.11, 0.37, 0.5, 0.99]) {
      const fits = (s: number) => s <= limit
      expect(fits(searchFitScale(fits, 0.1))).toBe(true)
    }
  })

  it('returns the floor when even that does not fit', () => {
    expect(searchFitScale(() => false, 0.2)).toBe(0.2)
  })
})

describe('rectInside', () => {
  const outer = { left: 0, top: 0, right: 10, bottom: 10 }
  it('accepts a rect inside, within sub-pixel slack', () => {
    expect(rectInside({ left: 1, top: 1, right: 9, bottom: 9 }, outer)).toBe(true)
    expect(rectInside({ left: -0.2, top: 0, right: 10.2, bottom: 10 }, outer)).toBe(true)
  })
  it('rejects a rect past any edge', () => {
    expect(rectInside({ left: -0.5, top: 0, right: 5, bottom: 5 }, outer)).toBe(false)
    expect(rectInside({ left: 0, top: -0.5, right: 5, bottom: 5 }, outer)).toBe(false)
    expect(rectInside({ left: 0, top: 0, right: 10.5, bottom: 5 }, outer)).toBe(false)
    expect(rectInside({ left: 0, top: 0, right: 5, bottom: 10.5 }, outer)).toBe(false)
  })
})
