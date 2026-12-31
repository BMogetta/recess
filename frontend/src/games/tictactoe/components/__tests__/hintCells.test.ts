import { describe, expect, it } from 'vitest'
import { hintCells } from '../TicTacToe'

const e = ''

describe('hintCells', () => {
  it('finds winning cells first, then cells that block a win', () => {
    const hints = hintCells(['X', 'X', e, 'O', 'O', e, e, e, e], 'X', 'O')
    expect(hints.get(2)).toBe('win')
    expect(hints.get(5)).toBe('block')
    expect(hints.size).toBe(2)
  })

  it('marks a cell that both wins and blocks as a win', () => {
    // Cell 2 completes X's top row and O's right column.
    const hints = hintCells(['X', 'X', e, e, e, 'O', e, e, 'O'], 'X', 'O')
    expect(hints.get(2)).toBe('win')
  })

  it('returns nothing once the board is won', () => {
    expect(hintCells(['X', 'X', 'X', 'O', 'O', e, e, e, e], 'X', 'O').size).toBe(0)
  })
})
