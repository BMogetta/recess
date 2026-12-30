import { describe, expect, it } from 'vitest'
import { computePosition, type PositionInput } from '../position'

const viewport = { width: 1000, height: 800 }

function place(over: Partial<PositionInput>) {
  return computePosition({
    anchor: { top: 100, left: 400, width: 100, height: 40 },
    floating: { width: 200, height: 300 },
    viewport,
    placement: 'bottom-start',
    offset: 8,
    padding: 8,
    ...over,
  })
}

describe('computePosition', () => {
  it('places below the anchor, aligned to its start edge', () => {
    expect(place({})).toMatchObject({ top: 148, left: 400, placement: 'bottom-start' })
  })

  it('aligns the end edges for -end placements', () => {
    expect(place({ placement: 'bottom-end' })).toMatchObject({ left: 300 })
  })

  it('centers on the anchor without an alignment', () => {
    expect(place({ placement: 'bottom' })).toMatchObject({ left: 350, placement: 'bottom' })
  })

  it('flips to the top when there is no room below and more above', () => {
    const r = place({ anchor: { top: 700, left: 400, width: 100, height: 40 } })
    expect(r.placement).toBe('top-start')
    expect(r.top).toBe(700 - 8 - 300)
  })

  it('keeps the preferred side when the opposite side has even less room', () => {
    const r = place({
      anchor: { top: 60, left: 400, width: 100, height: 40 },
      floating: { width: 200, height: 760 },
    })
    expect(r.placement).toBe('bottom-start')
    // Capped to the room below, so it starts under the anchor and scrolls.
    expect(r.top).toBe(108)
    expect(r.maxHeight).toBe(800 - 100 - 8 - 8)
  })

  it('shifts inside the viewport near the right edge', () => {
    const r = place({ anchor: { top: 100, left: 950, width: 40, height: 40 } })
    expect(r.left).toBe(1000 - 200 - 8)
  })

  it('shifts inside the viewport near the left edge', () => {
    const r = place({
      placement: 'bottom-end',
      anchor: { top: 100, left: 4, width: 40, height: 40 },
    })
    expect(r.left).toBe(8)
  })

  it('flips horizontal placements too', () => {
    const r = place({
      placement: 'right-start',
      anchor: { top: 100, left: 900, width: 40, height: 40 },
    })
    expect(r.placement).toBe('left-start')
    expect(r.left).toBe(900 - 8 - 200)
  })

  it('reports the room on the chosen side as max height', () => {
    expect(place({}).maxHeight).toBe(800 - 140 - 8 - 8)
  })

  it('pins to the padding when the panel is wider than the viewport', () => {
    const r = place({ floating: { width: 2000, height: 100 } })
    expect(r.left).toBe(8)
    expect(r.maxWidth).toBe(1000 - 16)
  })
})
