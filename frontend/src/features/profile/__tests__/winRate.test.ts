import { describe, expect, it } from 'vitest'
import { formatWinRate } from '../winRate'

describe('formatWinRate', () => {
  it('divides wins by decided games only', () => {
    // 143 decided games; solo runs and cooperative games are not passed in.
    expect(formatWinRate({ wins: 81, losses: 52, draws: 7, forfeits: 3 })).toBe('57%')
  })

  it('shows a dash with no decided game', () => {
    expect(formatWinRate({ wins: 0, losses: 0, draws: 0, forfeits: 0 })).toBe('—')
  })

  it('counts forfeits as decided', () => {
    expect(formatWinRate({ wins: 1, losses: 0, draws: 0, forfeits: 1 })).toBe('50%')
  })
})
