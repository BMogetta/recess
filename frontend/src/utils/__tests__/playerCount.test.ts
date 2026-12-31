import { describe, expect, it } from 'vitest'
import { i18n } from '@/lib/i18n'
import { formatGamePlayerCount, formatPlayerCount } from '../playerCount'

describe('formatPlayerCount', () => {
  const en = i18n.getFixedT('en')
  const es = i18n.getFixedT('es')

  it('shows a single count when min equals max', () => {
    expect(formatPlayerCount(en, 2, 2)).toBe('2 players')
    expect(formatPlayerCount(es, 2, 2)).toBe('2 jugadores')
  })

  it('uses the singular for one player', () => {
    expect(formatPlayerCount(en, 1, 1)).toBe('1 player')
    expect(formatPlayerCount(es, 1, 1)).toBe('1 jugador')
  })

  it('shows a range when min and max differ', () => {
    expect(formatPlayerCount(en, 2, 5)).toBe('2–5 players')
    expect(formatPlayerCount(es, 2, 5)).toBe('2–5 jugadores')
  })

  it('normalizes reversed bounds', () => {
    expect(formatPlayerCount(en, 4, 2)).toBe('2–4 players')
  })
})

describe('formatGamePlayerCount', () => {
  const en = i18n.getFixedT('en')

  it('uses the table range for a game without solo play', () => {
    expect(formatGamePlayerCount(en, { min_players: 2, max_players: 4 })).toBe('2–4 players')
  })

  it('starts at one player for a game with solo play', () => {
    expect(formatGamePlayerCount(en, { min_players: 2, max_players: 4, solo: true })).toBe(
      '1–4 players',
    )
  })
})
