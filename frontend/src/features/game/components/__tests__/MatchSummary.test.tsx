import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { getFixture, type PreviewGame } from '@/features/devtools/games-preview/fixtures'
import { i18n } from '@/lib/i18n'
import { GameOverPanel } from '../GameOverPanel'
import { MatchSummary, type MatchSummaryProps } from '../MatchSummary'

function fixtureProps(game: PreviewGame, scenario: 'gameOver' | 'victory' | 'defeat') {
  const f = getFixture(game, scenario)
  return {
    gameId: game,
    state: f.state,
    players: f.players,
    localPlayerId: f.localPlayerId,
    isSpectator: f.isSpectator,
    result: {
      winnerId: f.winnerId,
      isDraw: !f.team && !f.winnerId,
      team: f.team ?? null,
    },
  }
}

function renderSummary(props: Partial<MatchSummaryProps> = {}) {
  const onClose = vi.fn()
  render(
    <MatchSummary
      {...fixtureProps('tictactoe', 'gameOver')}
      rating={null}
      actions={<button type='button'>Rematch</button>}
      onClose={onClose}
      {...props}
    />,
  )
  return { onClose }
}

const actionDefaults = {
  isSpectator: false,
  isRanked: false,
  votedRematch: false,
  rematchVotes: 0,
  totalPlayers: 2,
  isRematchPending: false,
  onBackToLobby: vi.fn(),
  onViewReplay: vi.fn(),
  onRematch: vi.fn(),
}

afterEach(async () => {
  await i18n.changeLanguage('en')
})

describe('MatchSummary headline', () => {
  it('names the dialog with the result and describes it with the reason', () => {
    renderSummary()
    const dialog = screen.getByRole('dialog', { name: 'Match over You won' })
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    expect(dialog).toHaveAccessibleDescription(
      'Three in a row on the diagonal from top left to bottom right.',
    )
  })

  it('names the winner when the viewer lost or watches', () => {
    const base = fixtureProps('tictactoe', 'gameOver')
    renderSummary({ result: { ...base.result, winnerId: 'p-ada' } })
    expect(screen.getByTestId('match-summary-title')).toHaveTextContent('ada wins')
  })

  it('says draw for a draw', () => {
    renderSummary({ result: { winnerId: null, isDraw: true, team: null } })
    expect(screen.getByTestId('match-summary-title')).toHaveTextContent('Draw')
  })

  it('focuses the headline, not an action, and closes on Escape', async () => {
    const { onClose } = renderSummary()
    expect(screen.getByTestId('match-summary-title')).toHaveFocus()
    await userEvent.keyboard('{Escape}')
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it('renders in Spanish', async () => {
    await i18n.changeLanguage('es')
    renderSummary()
    expect(screen.getByRole('dialog', { name: 'Fin de la partida Ganaste' })).toBeInTheDocument()
    expect(screen.getByTestId('match-summary-reason')).toHaveTextContent(
      'Tres en línea en la diagonal de arriba a la izquierda hacia abajo a la derecha.',
    )
  })
})

describe('MatchSummary rating line', () => {
  it('shows the change in ranked', () => {
    renderSummary({ rating: { status: 'ready', before: 1200, after: 1216 } })
    expect(screen.getByTestId('match-summary-rating')).toHaveTextContent('Rating 1200 → 1216 (+16)')
  })

  it('shows a loss with its sign', () => {
    renderSummary({ rating: { status: 'ready', before: 1200, after: 1191 } })
    expect(screen.getByTestId('match-summary-rating')).toHaveTextContent('(-9)')
  })

  it('says when the rating is still updating or unavailable', () => {
    renderSummary({ rating: { status: 'pending' } })
    expect(screen.getByTestId('match-summary-rating')).toHaveTextContent('Updating your rating')
  })

  it('has no rating line outside ranked', () => {
    renderSummary({ rating: null })
    expect(screen.queryByTestId('match-summary-rating')).not.toBeInTheDocument()
  })
})

describe('MatchSummary game bodies', () => {
  it('TicTacToe: final board and the winning line in words', () => {
    renderSummary()
    expect(screen.getByTestId('ttt-summary-line')).toHaveTextContent(
      'Winning line: the diagonal from top left to bottom right (X)',
    )
    expect(screen.getByTestId('ttt-summary-board')).toHaveAccessibleName(/Cell 1: X/)
  })

  it('Borderwatch: why it was won and the final posts', () => {
    renderSummary({ ...fixtureProps('borderwatch', 'gameOver') })
    expect(screen.getByTestId('match-summary-reason')).toHaveTextContent(
      /^Three adjacent posts: \d to \d\.$/,
    )
    const posts = within(screen.getByTestId('bw-summary-posts')).getAllByRole('listitem')
    expect(posts).toHaveLength(9)
    expect(posts[2]).toHaveTextContent('Post 3: you')
    expect(screen.getByTestId('bw-summary-counts')).toHaveTextContent(/you: \d+ posts/)
  })

  it('Central Yard: seals, reason and the deciding round', () => {
    renderSummary({ ...fixtureProps('centralyard', 'gameOver') })
    expect(screen.getByTestId('match-summary-reason')).toHaveTextContent(
      /^First to 2 Respect Seals\. Last round: /,
    )
    expect(screen.getByTestId('cy-summary-seals')).toHaveTextContent('you: 2/2 Respect Seals')
    expect(screen.getByTestId('cy-round-breakdown')).toBeInTheDocument()
  })

  it('Central Yard: a surrender has no scoring reason and no stale round', () => {
    const base = fixtureProps('centralyard', 'gameOver')
    const state = { ...(base.state as Record<string, unknown>), phase: 'playing', winner_id: '' }
    renderSummary({ ...base, state })
    expect(screen.queryByTestId('match-summary-reason')).not.toBeInTheDocument()
    expect(screen.queryByTestId('cy-round-breakdown')).not.toBeInTheDocument()
  })

  it('Central Yard: a drawn match says so and uses the singular for one seal', () => {
    const base = fixtureProps('centralyard', 'gameOver')
    const state = { ...(base.state as Record<string, unknown>), winner_id: '', seals_to_win: 1 }
    renderSummary({ ...base, state, result: { winnerId: null, isDraw: true, team: null } })
    expect(screen.getByTestId('match-summary-reason')).toHaveTextContent(
      /^Nobody reached the seals to win\./,
    )
    expect(screen.getByTestId('cy-summary-seals')).toHaveTextContent(/\/1 Respect Seal(?!s)/)
  })

  it('Root Access: tokens per player and the match winner tagged in text', () => {
    renderSummary({ ...fixtureProps('rootaccess', 'gameOver') })
    expect(screen.getByTestId('match-summary-reason')).toHaveTextContent(
      /^First to \d+ Access Tokens\.$/,
    )
    const rows = within(screen.getByTestId('ra-summary-standings')).getAllByRole('listitem')
    expect(rows[0]).toHaveTextContent('you')
    expect(rows[0]).toHaveTextContent('Winner')
    expect(screen.getByTestId('ra-summary-last-round')).toHaveTextContent('Last round: you')
  })

  it('Containment Protocol: team outcome, score and rating band', () => {
    renderSummary({ ...fixtureProps('containmentprotocol', 'victory') })
    expect(screen.getByTestId('match-summary-title')).toHaveTextContent('Team victory')
    expect(screen.getByTestId('cp-summary-score')).toHaveTextContent('Team score 25/25')
    expect(screen.getByTestId('cp-summary-rating')).toHaveTextContent('Perfect protocol')
  })

  it('Containment Protocol: an abandoned game shows the platform result, not the mid-game state', () => {
    const base = fixtureProps('containmentprotocol', 'victory')
    const state = {
      ...(base.state as Record<string, unknown>),
      outcome: '',
      end_reason: '',
      score: 12,
    }
    renderSummary({
      ...base,
      state,
      result: {
        winnerId: null,
        isDraw: false,
        team: { outcome: 'defeat', score: 0, max_score: 25 },
      },
    })
    expect(screen.getByTestId('match-summary-reason')).toHaveTextContent('The game was abandoned.')
    expect(screen.getByTestId('cp-summary-outcome')).toHaveTextContent('Detonation')
    expect(screen.getByTestId('cp-summary-score')).toHaveTextContent('Team score 0/25')
  })

  it('Containment Protocol defeat reads as a loss in text', () => {
    renderSummary({ ...fixtureProps('containmentprotocol', 'defeat') })
    expect(screen.getByTestId('match-summary-title')).toHaveTextContent('Team defeat')
  })
})

describe('GameOverPanel', () => {
  it('lets the final board show for a moment before the summary opens', async () => {
    render(
      <GameOverPanel
        {...fixtureProps('tictactoe', 'gameOver')}
        rating={null}
        revealDelayMs={50}
        actions={actionDefaults}
      />,
    )
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
  })

  it('puts the actions in the dialog and keeps them working', async () => {
    const onRematch = vi.fn()
    render(
      <GameOverPanel
        {...fixtureProps('tictactoe', 'gameOver')}
        rating={null}
        revealDelayMs={0}
        actions={{ ...actionDefaults, onRematch }}
      />,
    )
    const dialog = screen.getByRole('dialog')
    await userEvent.click(within(dialog).getByTestId('rematch-btn'))
    expect(onRematch).toHaveBeenCalledTimes(1)
    expect(within(dialog).getByTestId('back-to-lobby-btn')).toBeInTheDocument()
  })

  it('leaves the actions under the board when closed and reopens from there', async () => {
    render(
      <GameOverPanel
        {...fixtureProps('tictactoe', 'gameOver')}
        rating={null}
        revealDelayMs={0}
        actions={actionDefaults}
      />,
    )
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(screen.getAllByTestId('rematch-btn')).toHaveLength(1)
    await userEvent.click(screen.getByTestId('show-summary-btn'))
    expect(screen.getByRole('dialog')).toBeInTheDocument()
    expect(screen.queryByTestId('show-summary-btn')).not.toBeInTheDocument()
  })

  it('shows back to queue instead of rematch in ranked', () => {
    render(
      <GameOverPanel
        {...fixtureProps('tictactoe', 'gameOver')}
        rating={{ status: 'ready', before: 1500, after: 1512 }}
        revealDelayMs={0}
        actions={{ ...actionDefaults, isRanked: true, onBackToQueue: vi.fn() }}
      />,
    )
    const dialog = screen.getByRole('dialog')
    expect(within(dialog).queryByTestId('rematch-btn')).not.toBeInTheDocument()
    expect(within(dialog).getByTestId('back-to-queue-btn')).toBeInTheDocument()
    expect(within(dialog).getByTestId('match-summary-rating')).toHaveTextContent('+12')
  })
})

describe('MatchSummary solo run', () => {
  const solo = {
    gameId: 'nogame',
    state: null,
    players: [{ id: 'p1', username: 'you' }],
    localPlayerId: 'p1',
    isSpectator: false,
    result: {
      winnerId: null,
      isDraw: false,
      team: { outcome: 'completed' as const, score: 31, max_score: 42 },
      solo: true,
    },
    rating: null,
  }

  it('shows the solo result and score with no team or rating wording', () => {
    render(<MatchSummary {...solo} actions={null} onClose={vi.fn()} />)
    const dialog = screen.getByRole('dialog', { name: 'Solo run over Run complete' })
    expect(within(dialog).getByTestId('match-summary-score')).toHaveTextContent('Score 31/42')
    expect(dialog).not.toHaveTextContent(/team/i)
    expect(within(dialog).queryByTestId('match-summary-rating-change')).toBeNull()
  })

  it('offers Play again as its rematch', () => {
    render(
      <GameOverPanel
        {...solo}
        revealDelayMs={0}
        actions={{ ...actionDefaults, totalPlayers: 1, isSolo: true }}
      />,
    )
    expect(screen.getByTestId('rematch-btn')).toHaveTextContent('Play again')
  })
})
