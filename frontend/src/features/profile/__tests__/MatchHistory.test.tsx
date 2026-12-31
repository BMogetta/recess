import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/lib/i18n'
import type { MatchHistoryEntry } from '@/lib/schema-generated.zod'
import { MatchHistory } from '../components/MatchHistory'

function makeMatch(overrides?: Partial<MatchHistoryEntry>): MatchHistoryEntry {
  return {
    id: 'r1',
    session_id: 's1',
    game_id: 'tictactoe',
    outcome: 'win',
    ended_by: 'win',
    duration_secs: 120,
    created_at: '2026-04-02T12:00:00Z',
    ...overrides,
  }
}

describe('MatchHistory', () => {
  it('renders match list', () => {
    const matches = [makeMatch(), makeMatch({ id: 'r2', outcome: 'loss' })]
    render(
      <MatchHistory
        matches={matches}
        total={2}
        page={0}
        pageSize={20}
        isLoading={false}
        onPageChange={vi.fn()}
        onViewReplay={vi.fn()}
      />,
    )
    expect(screen.getAllByRole('button')).toHaveLength(2)
  })

  it('shows outcome badges', () => {
    render(
      <MatchHistory
        matches={[makeMatch({ outcome: 'win' }), makeMatch({ id: 'r2', outcome: 'loss' })]}
        total={2}
        page={0}
        pageSize={20}
        isLoading={false}
        onPageChange={vi.fn()}
        onViewReplay={vi.fn()}
      />,
    )
    expect(screen.getByText('win')).toBeInTheDocument()
    expect(screen.getByText('loss')).toBeInTheDocument()
  })

  it('shows a cooperative result as the team outcome and score', () => {
    render(
      <MatchHistory
        matches={[
          makeMatch({
            game_id: 'containmentprotocol',
            outcome: 'cooperative',
            team: { outcome: 'victory', score: 25, max_score: 25 },
            opponent_username: 'teammate',
          }),
        ]}
        total={1}
        page={0}
        pageSize={20}
        isLoading={false}
        onPageChange={vi.fn()}
        onViewReplay={vi.fn()}
      />,
    )
    expect(screen.getByTestId('match-team-0')).toHaveTextContent('Team victory 25/25')
    expect(screen.getByTestId('match-team-0')).toHaveAttribute('data-outcome', 'win')
    expect(screen.getByTestId('match-opponent-0')).toHaveTextContent('with')
    expect(screen.queryByText('cooperative')).not.toBeInTheDocument()
  })

  describe('a solo run', () => {
    const solo = makeMatch({
      game_id: 'rootaccess',
      outcome: 'forfeit',
      ended_by: 'forfeit',
      solo: true,
      team: { outcome: 'defeat', score: 31, max_score: 60 },
    })
    const renderSolo = () =>
      render(
        <MatchHistory
          matches={[solo]}
          total={1}
          page={0}
          pageSize={20}
          isLoading={false}
          onPageChange={vi.fn()}
          onViewReplay={vi.fn()}
        />,
      )

    afterEach(async () => {
      await i18n.changeLanguage('en')
    })

    it('reads "Solo" with its outcome and score, with no opponent', () => {
      renderSolo()
      expect(screen.getByTestId('match-solo-0')).toHaveTextContent(/^Solo$/)
      expect(screen.getByTestId('match-team-0')).toHaveTextContent('Defeat 31/60')
      expect(screen.queryByTestId('match-opponent-0')).not.toBeInTheDocument()
      expect(screen.queryByText('Unknown')).not.toBeInTheDocument()
      expect(screen.queryByText(/Team/)).not.toBeInTheDocument()
    })

    it('reads "En solitario" in Spanish', async () => {
      await i18n.changeLanguage('es')
      renderSolo()
      expect(screen.getByTestId('match-solo-0')).toHaveTextContent(/^En solitario$/)
      expect(screen.getByTestId('match-team-0')).toHaveTextContent('Derrota 31/60')
    })
  })

  it('shows loading state', () => {
    render(
      <MatchHistory
        matches={[]}
        total={0}
        page={0}
        pageSize={20}
        isLoading={true}
        onPageChange={vi.fn()}
        onViewReplay={vi.fn()}
      />,
    )
    expect(screen.getByText('Loading matches...')).toBeInTheDocument()
  })

  it('shows empty state', () => {
    render(
      <MatchHistory
        matches={[]}
        total={0}
        page={0}
        pageSize={20}
        isLoading={false}
        onPageChange={vi.fn()}
        onViewReplay={vi.fn()}
      />,
    )
    expect(screen.getByText('No matches played yet.')).toBeInTheDocument()
  })

  it('calls onViewReplay when clicking a match', () => {
    const onViewReplay = vi.fn()
    render(
      <MatchHistory
        matches={[makeMatch({ session_id: 'session-123' })]}
        total={1}
        page={0}
        pageSize={20}
        isLoading={false}
        onPageChange={vi.fn()}
        onViewReplay={onViewReplay}
      />,
    )
    fireEvent.click(screen.getByText('tictactoe'))
    expect(onViewReplay).toHaveBeenCalledWith('session-123')
  })

  it('formats duration correctly', () => {
    render(
      <MatchHistory
        matches={[makeMatch({ duration_secs: 185 })]}
        total={1}
        page={0}
        pageSize={20}
        isLoading={false}
        onPageChange={vi.fn()}
        onViewReplay={vi.fn()}
      />,
    )
    expect(screen.getByText('3m 5s')).toBeInTheDocument()
  })

  it('shows pagination when more than one page', () => {
    render(
      <MatchHistory
        matches={[makeMatch()]}
        total={40}
        page={0}
        pageSize={20}
        isLoading={false}
        onPageChange={vi.fn()}
        onViewReplay={vi.fn()}
      />,
    )
    expect(screen.getByText('1 / 2')).toBeInTheDocument()
    expect(screen.getByText('← Prev')).toBeDisabled()
    expect(screen.getByText('Next →')).not.toBeDisabled()
  })

  it('calls onPageChange when clicking next', () => {
    const onPageChange = vi.fn()
    render(
      <MatchHistory
        matches={[makeMatch()]}
        total={40}
        page={0}
        pageSize={20}
        isLoading={false}
        onPageChange={onPageChange}
        onViewReplay={vi.fn()}
      />,
    )
    fireEvent.click(screen.getByText('Next →'))
    expect(onPageChange).toHaveBeenCalledWith(1)
  })

  it('hides pagination when single page', () => {
    render(
      <MatchHistory
        matches={[makeMatch()]}
        total={1}
        page={0}
        pageSize={20}
        isLoading={false}
        onPageChange={vi.fn()}
        onViewReplay={vi.fn()}
      />,
    )
    expect(screen.queryByText('← Prev')).not.toBeInTheDocument()
  })
})
