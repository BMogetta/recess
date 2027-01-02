import { describe, expect, it } from 'vitest'
import {
  fanPose,
  fanStep,
  getFlyOutTarget,
  inspectPose,
  seededTilt,
  slideInVariants,
} from '../animations'

function mockRect(left: number, top: number, width: number, height: number): DOMRect {
  return {
    left,
    top,
    width,
    height,
    right: left + width,
    bottom: top + height,
    x: left,
    y: top,
    toJSON: () => ({}),
  }
}

describe('getFlyOutTarget', () => {
  it('returns delta between source and target centers', () => {
    const source = { getBoundingClientRect: () => mockRect(100, 200, 120, 168) } as HTMLElement
    const target = { getBoundingClientRect: () => mockRect(400, 50, 120, 168) } as HTMLElement

    const result = getFlyOutTarget(source, target)

    expect(result.x).toBe(300) // (400+60) - (100+60)
    expect(result.y).toBe(-150) // (50+84) - (200+84)
  })

  it('flies off-screen when target is null', () => {
    const source = { getBoundingClientRect: () => mockRect(100, 200, 120, 168) } as HTMLElement

    const result = getFlyOutTarget(source, null)

    expect(result.x).toBe(0)
    expect(result.y).toBe(-window.innerHeight)
  })
})

describe('slideInVariants', () => {
  it('has initial, animate, and exit states', () => {
    expect(slideInVariants).toHaveProperty('initial')
    expect(slideInVariants).toHaveProperty('animate')
    expect(slideInVariants).toHaveProperty('exit')
  })

  it('starts with opacity 0 and ends with opacity 1', () => {
    expect((slideInVariants.initial as Record<string, number>).opacity).toBe(0)
    expect((slideInVariants.animate as Record<string, number>).opacity).toBe(1)
  })
})

describe('fan geometry', () => {
  it('is symmetric and flat for a single card', () => {
    expect(fanPose(0, 1)).toEqual({ rotate: 0, y: 0 })
    const left = fanPose(0, 5)
    const right = fanPose(4, 5)
    expect(left.rotate).toBe(-right.rotate)
    expect(left.y).toBe(right.y)
    expect(fanPose(2, 5)).toEqual({ rotate: 0, y: 0 })
  })

  it('drops the outer cards less with a flatter arc', () => {
    const flat = fanPose(0, 11, 22, 1).y
    expect(flat).toBeGreaterThan(0)
    expect(flat).toBeLessThan(fanPose(0, 11, 22).y)
    // The middle card stays put whatever the arc.
    expect(fanPose(5, 11, 22, 1).y).toBe(0)
  })

  it('fits the hand in the available width without exceeding card spacing', () => {
    expect(fanStep(5, 2000, 100)).toBe(108)
    expect(fanStep(5, 500, 100)).toBe(100)
    expect(fanStep(20, 300, 100)).toBe(28)
  })

  it('gives each id a stable tilt within range', () => {
    expect(seededTilt('card-1')).toBe(seededTilt('card-1'))
    for (const id of ['a', 'b', 'c', 'discard-17']) {
      expect(Math.abs(seededTilt(id, 7))).toBeLessThanOrEqual(7)
    }
  })
})

describe('inspectPose', () => {
  const fan = { x: 0, y: 6, rotate: -12 }

  it('stands the card upright and lifts it off the fan', () => {
    const p = inspectPose(fan, 80)
    expect(p.rotate).toBe(0)
    expect(p.x).toBe(0)
    expect(p.y).toBe(6 - 16)
  })

  it('grows small cards most and large cards at least by a quarter', () => {
    expect(inspectPose(fan, 60).scale).toBe(1.6)
    expect(inspectPose(fan, 152).scale).toBeCloseTo(1.25)
    expect(inspectPose(fan, 300).scale).toBe(1.25)
    expect(inspectPose(fan, 100).scale).toBeCloseTo(1.6)
    expect(inspectPose(fan, 130).scale).toBeCloseTo(190 / 130)
  })

  it('falls back to a sane size before the card is measured', () => {
    const p = inspectPose(fan, 0)
    expect(p.scale).toBe(1.6)
    expect(Number.isFinite(p.y)).toBe(true)
  })
})
