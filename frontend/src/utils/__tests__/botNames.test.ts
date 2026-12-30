import { describe, expect, it } from 'vitest'
import { i18n } from '@/lib/i18n'
import { botDisplayName, botNumbers, withBotDisplayNames } from '@/utils/botNames'

const players = [
  { id: 'h1', username: 'alice', is_bot: false, seat: 0 },
  { id: 'b2', username: 'bot:easy:ffff0000', is_bot: true, bot_profile: 'easy', seat: 3 },
  { id: 'b1', username: 'bot:hard:ab12cd34', is_bot: true, bot_profile: 'hard', seat: 1 },
]

describe('botNames', () => {
  it('numbers bots by seat, ignoring humans', () => {
    expect([...botNumbers(players).entries()]).toEqual([
      ['b1', 1],
      ['b2', 2],
    ])
  })

  it('falls back to list order for players without a seat', () => {
    const unseated = players.map(({ seat: _seat, ...p }) => p)
    expect(botNumbers(unseated).get('b2')).toBe(1)
    expect(botNumbers(unseated).get('b1')).toBe(2)
  })

  it('builds the display name in English and Spanish', () => {
    expect(botDisplayName(i18n.getFixedT('en'), 'hard', 2)).toBe('Bot Hard #2')
    expect(botDisplayName(i18n.getFixedT('es'), 'hard', 2)).toBe('Bot Difícil #2')
    expect(botDisplayName(i18n.getFixedT('en'), undefined, 3)).toBe('Bot #3')
    expect(botDisplayName(i18n.getFixedT('en'), 'legendary', 1)).toBe('Bot #1')
  })

  it('replaces only bot usernames and keeps ids and profiles', () => {
    const out = withBotDisplayNames(players, i18n.getFixedT('en'))
    expect(out.map(p => p.username)).toEqual(['alice', 'Bot Easy #2', 'Bot Hard #1'])
    expect(out.map(p => p.id)).toEqual(['h1', 'b2', 'b1'])
    expect(out[2].bot_profile).toBe('hard')
    expect(players[2].username).toBe('bot:hard:ab12cd34')
  })

  it('returns a list without bots as is', () => {
    const humans = [players[0]]
    expect(withBotDisplayNames(humans, i18n.getFixedT('en'))).toBe(humans)
  })
})
