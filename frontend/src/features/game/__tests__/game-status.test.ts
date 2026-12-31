import { describe, expect, it } from 'vitest'
import { i18n } from '@/lib/i18n'
import { canVotePause, type GameStatusInput, gameStatusText } from '../game-status'

const en = i18n.getFixedT('en')
const es = i18n.getFixedT('es')

const base: GameStatusInput = {
  gameId: 'rootaccess',
  localPlayerId: 'p1',
  isSpectator: false,
  isSuspended: false,
  isMyTurn: false,
  isSolo: false,
  gameOver: { winnerId: null, isDraw: false, team: null },
}

const team = { outcome: 'victory' as const, score: 42, max_score: 42 }

describe('gameStatusText', () => {
  it('names the opponent at a table and never in a solo run', () => {
    expect(gameStatusText(en, base)).toBe("Opponent's turn")
    expect(gameStatusText(en, { ...base, isSolo: true })).toBe('Waiting for the game...')
    expect(gameStatusText(en, { ...base, isSolo: true, isMyTurn: true })).toBe('Your turn')
  })

  it('reads a solo result without "team"', () => {
    const over = { winnerId: null, isDraw: false, team }
    expect(gameStatusText(en, { ...base, isSolo: true, gameOver: over })).toBe('Victory: 42/42')
    expect(gameStatusText(es, { ...base, isSolo: true, gameOver: over })).toBe('Victoria: 42/42')
  })

  it('keeps the team wording for a cooperative table', () => {
    const over = { winnerId: null, isDraw: false, team }
    expect(gameStatusText(en, { ...base, gameOver: over })).toBe('Team victory: 42/42')
  })

  it('reads a result with one loser and no single winner', () => {
    const over = { winnerId: null, isDraw: false, team: null, loserId: 'p2', isOver: true }
    expect(gameStatusText(en, { ...base, gameOver: over })).toBe('You won!')
    expect(gameStatusText(en, { ...base, gameOver: { ...over, loserId: 'p1' } })).toBe('You lost.')
    expect(gameStatusText(en, { ...base, isSpectator: true, gameOver: over })).toBe('Game over')
    // A result without a loser (a reload) never reads as someone's turn.
    expect(gameStatusText(en, { ...base, gameOver: { ...over, loserId: null } })).toBe('Game over')
  })

  it('keeps the competitive results', () => {
    expect(gameStatusText(en, { ...base, gameOver: { ...base.gameOver, winnerId: 'p1' } })).toBe(
      'You won!',
    )
    expect(gameStatusText(en, { ...base, gameOver: { ...base.gameOver, winnerId: 'p2' } })).toBe(
      'You lost.',
    )
    expect(gameStatusText(en, { ...base, isSuspended: true })).toBe('Game paused')
  })
})

describe('canVotePause', () => {
  const live = {
    isSolo: false,
    isSpectator: false,
    isOver: false,
    isSuspended: false,
    votedPause: false,
  }

  it('offers a pause at a live table', () => {
    expect(canVotePause(live)).toBe(true)
  })

  it('never offers a pause in a solo run', () => {
    expect(canVotePause({ ...live, isSolo: true })).toBe(false)
  })

  it('hides it for spectators, after the end and once voted', () => {
    expect(canVotePause({ ...live, isSpectator: true })).toBe(false)
    expect(canVotePause({ ...live, isOver: true })).toBe(false)
    expect(canVotePause({ ...live, votedPause: true })).toBe(false)
  })
})
