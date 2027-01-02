import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { GAME_SCENARIOS, PREVIEW_GAMES } from '../fixtures'
import { GamesPreview } from '../GamesPreview'

vi.mock('@/lib/sfx/engine', () => ({
  sfx: { play: vi.fn(), preload: vi.fn() },
}))

afterEach(() => {
  document.documentElement.removeAttribute('data-theme')
  localStorage.clear()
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
        } else if (game === 'bureaucracy') {
          expect(screen.getByTestId('bu-board')).toBeInTheDocument()
        } else if (game === 'forgedprovenance') {
          expect(screen.getByTestId('fp-board')).toBeInTheDocument()
        } else {
          expect(screen.getByTestId('central-discard')).toBeInTheDocument()
        }
      })
    }
  }

  it('renders the solo run chrome with no pause, then its summary', () => {
    render(<GamesPreview game='solo' scenario='mid' theme='dark' onChange={vi.fn()} />)
    expect(screen.getByTestId('preview-solo')).toBeInTheDocument()
    expect(screen.queryByTestId('pause-btn')).toBeNull()
    expect(screen.getByTestId('game-status')).toHaveTextContent('Your turn')
    fireEvent.click(screen.getByTestId('preview-solo-victory'))
    expect(screen.getByTestId('match-summary-score')).toHaveTextContent('Score 42/42')
    expect(screen.getByTestId('rematch-btn')).toHaveTextContent('Play again')
  })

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

  it('keeps every control in the floating panel, out of the page', () => {
    const onChange = vi.fn()
    render(<GamesPreview game='tictactoe' scenario='start' theme='dark' onChange={onChange} />)
    // Closed: nothing but the game page and the floating button.
    expect(screen.queryByTestId('preview-controls')).toBeNull()
    expect(screen.getByTestId('preview-app-header')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Preview controls' }))
    const panel = screen.getByTestId('preview-controls')
    // Portaled to the body, never inside the previewed page.
    expect(screen.getByTestId('games-preview')).not.toContainElement(panel)
    fireEvent.click(screen.getByTestId('preview-theme-slate'))
    fireEvent.click(screen.getByTestId('preview-game-rootaccess'))
    fireEvent.click(screen.getByTestId('preview-scenario-gameOver'))
    fireEvent.click(screen.getByTestId('preview-lang-es'))
    expect(onChange).toHaveBeenNthCalledWith(1, { theme: 'slate' })
    expect(onChange).toHaveBeenNthCalledWith(2, { game: 'rootaccess' })
    expect(onChange).toHaveBeenNthCalledWith(3, { scenario: 'gameOver' })
    expect(onChange).toHaveBeenNthCalledWith(4, { lang: 'es' })
  })

  it('refuses the next move from the Reject next move tool', () => {
    render(<GamesPreview game='tictactoe' scenario='start' theme='dark' onChange={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'Preview controls' }))
    fireEvent.click(screen.getByTestId('preview-reject-next'))
    expect(screen.getByTestId('preview-reject-next')).toHaveAttribute('aria-pressed', 'true')
    fireEvent.click(screen.getByRole('button', { name: 'Cell 4' }))
    expect(screen.queryByRole('button', { name: 'Cell 4: X' })).toBeNull()
    expect(screen.getByTestId('preview-reject-next')).toHaveAttribute('aria-pressed', 'false')
    fireEvent.click(screen.getByRole('button', { name: 'Cell 4' }))
    expect(screen.getByRole('button', { name: 'Cell 4: X' })).toBeInTheDocument()
  })

  it('disarms Reject next move on reset', () => {
    render(<GamesPreview game='tictactoe' scenario='start' theme='dark' onChange={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'Preview controls' }))
    fireEvent.click(screen.getByTestId('preview-reject-next'))
    fireEvent.click(screen.getByTestId('preview-reset'))
    expect(screen.getByTestId('preview-reject-next')).toHaveAttribute('aria-pressed', 'false')
  })

  it('applies a local TicTacToe move through the preview reducer', () => {
    render(<GamesPreview game='tictactoe' scenario='start' theme='dark' onChange={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'Cell 4' }))
    expect(screen.getByRole('button', { name: 'Cell 4: X' })).toBeInTheDocument()
  })
})

describe('GamesPreview card gallery', () => {
  it('shows every card of every card game at each size', () => {
    render(<GamesPreview game='gallery' scenario='start' theme='dark' onChange={vi.fn()} />)
    const count = (id: string) =>
      screen.getByTestId(`card-gallery-${id}`).querySelectorAll('figure').length
    // 9 shared sizes; Containment Protocol adds a 16px discard size.
    // Root Access: 10 cards, full and compact.
    expect(count('rootaccess')).toBe(20 * 9)
    // Borderwatch: 6 factions x 9 values, 9 orders, 2 backs.
    expect(count('borderwatch')).toBe((54 + 9 + 2) * 9)
    // Central Yard: 6 goods, the favor card, the back.
    expect(count('centralyard')).toBe(8 * 9)
    // Containment Protocol: 6 systems x 5 values, 3 hidden clue states, the back.
    expect(count('containmentprotocol')).toBe((30 + 3 + 1) * 10)
    // Bureaucracy: 8 dossier types, the back.
    expect(count('bureaucracy')).toBe(9 * 9)
    // Over a thousand cards: slow under a loaded parallel run.
  }, 30_000)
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
