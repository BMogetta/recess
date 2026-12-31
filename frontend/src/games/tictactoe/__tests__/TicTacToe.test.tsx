import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import { TicTacToeBoard, type TicTacToeState } from '..'
import { hintCells } from '../components/TicTacToe'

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

  describe('move hints', () => {
    afterEach(() => useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } }))

    it('finds winning cells first, then cells that block a win', () => {
      const hints = hintCells(['X', 'X', e, 'O', 'O', e, e, e, e], 'X', 'O')
      expect(hints.get(2)).toBe('win')
      expect(hints.get(5)).toBe('block')
      expect(hints.size).toBe(2)
      expect(hintCells(['X', 'X', 'X', 'O', 'O', e, e, e, e], 'X', 'O').size).toBe(0)
    })

    it('marks and names the hinted cells on my turn when the setting is on', () => {
      useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, show_move_hints: true } })
      render(
        <TicTacToeBoard
          state={state(['X', 'X', e, 'O', 'O', e, e, e, e])}
          currentPlayerId='me'
          localPlayerId='me'
          onMove={vi.fn()}
          disabled={false}
        />,
      )
      expect(screen.getByRole('button', { name: 'Cell 2. Winning move' })).toHaveAttribute(
        'data-hint',
        'win',
      )
      expect(
        screen.getByRole('button', { name: "Cell 5. Blocks your opponent's win" }),
      ).toBeInTheDocument()
    })

    it('shows no hints with the setting off', () => {
      useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, show_move_hints: false } })
      render(
        <TicTacToeBoard
          state={state(['X', 'X', e, 'O', 'O', e, e, e, e])}
          currentPlayerId='me'
          localPlayerId='me'
          onMove={vi.fn()}
          disabled={false}
        />,
      )
      expect(document.querySelector('[data-hint]')).toBeNull()
    })
  })
})
