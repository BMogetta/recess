import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { TicTacToeBoard, type TicTacToeState } from '..'

vi.mock('@/stores/roomStore', () => ({
  useRoomStore: (selector: (s: unknown) => unknown) => selector({ presenceMap: {} }),
}))

const e = ''
function state(board: string[]): TicTacToeState {
  return { board, marks: { me: 'X', you: 'O' }, players: ['me', 'you'] }
}

describe('TicTacToeBoard', () => {
  it('sends the clicked cell on my turn and keeps occupied cells disabled', () => {
    const onMove = vi.fn()
    render(
      <TicTacToeBoard
        state={state(['X', e, e, e, e, e, e, e, e])}
        currentPlayerId='me'
        localPlayerId='me'
        onMove={onMove}
        disabled={false}
      />,
    )
    expect(screen.getByRole('button', { name: 'Cell 0: X' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: 'Cell 4' }))
    expect(onMove).toHaveBeenCalledWith(4)
  })

  it('disables every cell when it is not my turn', () => {
    render(
      <TicTacToeBoard
        state={state([e, e, e, e, e, e, e, e, e])}
        currentPlayerId='you'
        localPlayerId='me'
        onMove={vi.fn()}
        disabled={true}
      />,
    )
    for (const cell of document.querySelectorAll('[data-cell]')) {
      expect(cell).toBeDisabled()
    }
  })

  it('highlights the completed line', () => {
    render(
      <TicTacToeBoard
        state={state(['X', 'O', 'O', e, 'X', e, e, e, 'X'])}
        currentPlayerId='you'
        localPlayerId='me'
        onMove={vi.fn()}
        disabled={true}
      />,
    )
    const winning = [...document.querySelectorAll('[data-win]')].map(c =>
      c.getAttribute('data-cell'),
    )
    expect(winning).toEqual(['0', '4', '8'])
  })
})
