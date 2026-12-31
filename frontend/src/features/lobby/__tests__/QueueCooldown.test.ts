import { describe, expect, it } from 'vitest'
import { formatCooldown } from '../components/QueueCooldown'

describe('formatCooldown', () => {
  it('uses m:ss under an hour and h:mm:ss from an hour up', () => {
    expect(formatCooldown(0)).toBe('0:00')
    expect(formatCooldown(59.2)).toBe('1:00')
    expect(formatCooldown(125)).toBe('2:05')
    expect(formatCooldown(1800)).toBe('30:00')
    expect(formatCooldown(7200)).toBe('2:00:00')
    expect(formatCooldown(3661)).toBe('1:01:01')
    expect(formatCooldown(-5)).toBe('0:00')
  })
})
