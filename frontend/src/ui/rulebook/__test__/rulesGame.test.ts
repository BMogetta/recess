import { beforeEach, describe, expect, it } from 'vitest'
import {
  contextGameIdFromPath,
  pickRulesGame,
  RULES_LAST_GAME_KEY,
  readLastRulesGame,
  rememberRulesGame,
} from '../rulesGame'

const available = ['tictactoe', 'rootaccess', 'centralyard', 'borderwatch']

const lookups = {
  session: (id: string) => ({ 's-1': 'borderwatch' })[id],
  room: (id: string) => ({ 'r-1': 'centralyard' })[id],
}

describe('contextGameIdFromPath', () => {
  it('reads the session game on a game page', () => {
    expect(contextGameIdFromPath('/game/s-1', lookups)).toBe('borderwatch')
  })

  it('reads the session game on a replay page', () => {
    expect(contextGameIdFromPath('/sessions/s-1/history', lookups)).toBe('borderwatch')
  })

  it('reads the room game on a room page', () => {
    expect(contextGameIdFromPath('/rooms/r-1', lookups)).toBe('centralyard')
    expect(contextGameIdFromPath('/rooms/r-1/', lookups)).toBe('centralyard')
  })

  it('has no context game elsewhere or when the data is not loaded', () => {
    expect(contextGameIdFromPath('/', lookups)).toBeUndefined()
    expect(contextGameIdFromPath('/profile/p-1', lookups)).toBeUndefined()
    expect(contextGameIdFromPath('/game/unknown', lookups)).toBeUndefined()
  })
})

describe('pickRulesGame', () => {
  it('opens on the game of the current page', () => {
    expect(
      pickRulesGame({ available, contextGameId: 'rootaccess', lastViewed: 'borderwatch' }),
    ).toBe('rootaccess')
  })

  it('falls back to the last viewed game outside a game or room', () => {
    expect(pickRulesGame({ available, lastViewed: 'borderwatch' })).toBe('borderwatch')
  })

  it('skips games without rules', () => {
    expect(pickRulesGame({ available, contextGameId: 'chess', lastViewed: 'centralyard' })).toBe(
      'centralyard',
    )
    expect(pickRulesGame({ available, lastViewed: 'chess' })).toBe('tictactoe')
  })

  it('defaults to the first game', () => {
    expect(pickRulesGame({ available })).toBe('tictactoe')
    expect(pickRulesGame({ available: [] })).toBeUndefined()
  })
})

describe('last viewed game', () => {
  beforeEach(() => window.sessionStorage.clear())

  it('round-trips through sessionStorage', () => {
    expect(readLastRulesGame()).toBeNull()
    rememberRulesGame('centralyard')
    expect(window.sessionStorage.getItem(RULES_LAST_GAME_KEY)).toBe('centralyard')
    expect(readLastRulesGame()).toBe('centralyard')
  })
})
