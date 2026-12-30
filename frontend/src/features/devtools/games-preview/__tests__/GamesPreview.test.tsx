import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { GAME_SCENARIOS, PREVIEW_GAMES } from '../fixtures'
import { GamesPreview } from '../GamesPreview'

vi.mock('@/lib/sfx', () => ({
  sfx: { play: vi.fn(), preload: vi.fn() },
}))

afterEach(() => {
  document.documentElement.removeAttribute('data-theme')
})

describe('GamesPreview', () => {
  for (const game of PREVIEW_GAMES) {
    for (const scenario of GAME_SCENARIOS[game]) {
      it(`renders ${game} in the ${scenario} fixture`, () => {
        render(<GamesPreview game={game} scenario={scenario} theme='dark' onChange={vi.fn()} />)
        expect(screen.getByTestId('preview-stage')).toBeInTheDocument()
        expect(screen.getByTestId('game-status')).not.toBeEmptyDOMElement()
        if (game === 'tictactoe') {
          expect(document.querySelectorAll('[data-cell]')).toHaveLength(9)
        } else if (game === 'centralyard') {
          expect(screen.getByTestId('cy-board')).toBeInTheDocument()
        } else if (game === 'borderwatch') {
          expect(screen.getByTestId('bw-board')).toBeInTheDocument()
        } else if (game === 'containmentprotocol') {
          expect(screen.getByTestId('cp-board')).toBeInTheDocument()
        } else {
          expect(screen.getByTestId('central-discard')).toBeInTheDocument()
        }
      })
    }
  }

  it('applies the selected theme to the document and restores it on unmount', () => {
    document.documentElement.setAttribute('data-theme', 'slate')
    const { rerender, unmount } = render(
      <GamesPreview game='tictactoe' scenario='start' theme='ivory' onChange={vi.fn()} />,
    )
    expect(document.documentElement.getAttribute('data-theme')).toBe('ivory')
    rerender(<GamesPreview game='tictactoe' scenario='start' theme='light' onChange={vi.fn()} />)
    expect(document.documentElement.getAttribute('data-theme')).toBe('light')
    unmount()
    expect(document.documentElement.getAttribute('data-theme')).toBe('slate')
  })

  it('reports theme, game and scenario changes', () => {
    const onChange = vi.fn()
    render(<GamesPreview game='tictactoe' scenario='start' theme='dark' onChange={onChange} />)
    fireEvent.click(screen.getByTestId('preview-theme-slate'))
    fireEvent.click(screen.getByTestId('preview-game-rootaccess'))
    fireEvent.click(screen.getByTestId('preview-scenario-gameOver'))
    expect(onChange).toHaveBeenNthCalledWith(1, { theme: 'slate' })
    expect(onChange).toHaveBeenNthCalledWith(2, { game: 'rootaccess' })
    expect(onChange).toHaveBeenNthCalledWith(3, { scenario: 'gameOver' })
  })

  it('applies a local TicTacToe move through the preview reducer', () => {
    render(<GamesPreview game='tictactoe' scenario='start' theme='dark' onChange={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'Cell 4' }))
    expect(screen.getByRole('button', { name: 'Cell 4: X' })).toBeInTheDocument()
  })
})

describe('GamesPreview card gallery', () => {
  it('shows every Root Access card at each size', () => {
    render(<GamesPreview game='gallery' scenario='start' theme='dark' onChange={vi.fn()} />)
    const gallery = screen.getByTestId('card-gallery')
    // 10 cards x 3 sizes
    expect(gallery.querySelectorAll('figure')).toHaveLength(30)
  })
})

describe('GamesPreview sheet kit', () => {
  it('marks an available cell, confirms it and reaches the score table', () => {
    render(<GamesPreview game='sheet' scenario='start' theme='dark' onChange={vi.fn()} />)
    const confirm = screen.getByRole('button', { name: 'Confirm' })
    expect(confirm).toBeDisabled()
    const available = screen.getAllByRole('button', { name: /, available$/ })[0]
    fireEvent.click(available)
    expect(confirm).toBeEnabled()
    fireEvent.click(confirm)
    expect(screen.getByRole('button', { name: 'Confirmed' })).toBeDisabled()
    fireEvent.click(screen.getByTestId('sheet-end-game'))
    expect(screen.getByRole('table', { name: /Final scores/ })).toBeInTheDocument()
  })
})

describe('GamesPreview ruin map', () => {
  it('renders the connected map with openings, a bridge and both creature blocks', () => {
    render(<GamesPreview game='sheet' scenario='start' theme='dark' onChange={vi.fn()} />)
    fireEvent.click(screen.getByTestId('sheet-sample-map'))
    expect(screen.getByTestId('opening-1a-2a')).toBeInTheDocument()
    expect(screen.getByTestId('connector-1c-3d')).toBeInTheDocument()
    expect(screen.queryByTestId('opening-1c-gnasher')).toBeNull()
    expect(
      screen.getByRole('button', { name: /^Hollow Warden, large creature/ }),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /^Bramble Gnasher/ }))
    expect(
      screen.getByRole('button', { name: /^Bramble Gnasher.*health 2 of 4 marked/ }),
    ).toBeInTheDocument()
  })
})
