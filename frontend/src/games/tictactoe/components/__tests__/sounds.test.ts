import { describe, expect, it } from 'vitest'
import { ticTacToeSoundEvents } from '../sounds'
import type { TicTacToeState } from '../TicTacToe'

const board = (cells: string) =>
  ({
    board: cells.split('').map(c => (c === '.' ? '' : c)),
    marks: {},
    players: [],
  }) as TicTacToeState

describe('tic-tac-toe sound events', () => {
  it('is quiet on the first render', () => {
    expect(ticTacToeSoundEvents(null, board('X........'))).toEqual([])
  })

  it('sounds a new mark', () => {
    expect(ticTacToeSoundEvents(board('X........'), board('XO.......'))).toEqual(['place'])
  })

  it('sounds a completed line once', () => {
    const before = board('XX.OO....')
    const won = board('XXXOO....')
    expect(ticTacToeSoundEvents(before, won)).toEqual(['place', 'line'])
    expect(ticTacToeSoundEvents(won, { ...won })).toEqual([])
  })
})
