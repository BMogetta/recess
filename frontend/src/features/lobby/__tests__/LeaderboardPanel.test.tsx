import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { players } from '@/lib/api'
import { queryClient as appQueryClient, keys } from '@/lib/queryClient'
import type { LeaderboardEntry } from '@/lib/schema-generated.zod'
import { defaultAvatarSpec } from '@/ui/avatar'
import { avatarDataUri } from '@/ui/avatar/renderAvatar'
import { leaderboard } from '../api'
import { LeaderboardPanel } from '../components/LeaderboardPanel'

vi.mock('@tanstack/react-router', () => ({
  Link: ({ children }: { children: ReactNode }) => <a href='/profile'>{children}</a>,
}))

vi.mock('../api', () => ({
  leaderboard: { get: vi.fn() },
}))

const entry: LeaderboardEntry = {
  rank: 1,
  player_id: 'p1',
  username: 'alice',
  is_bot: false,
  display_rating: 1512,
  games_played: 7,
  wins: 4,
  losses: 2,
  draws: 1,
}

// Same defaults as the app (30s staleTime), so a board fetched moments ago
// counts as fresh unless the panel opts out.
function newClient() {
  return new QueryClient({ defaultOptions: appQueryClient.getDefaultOptions() })
}

function panel(qc: QueryClient, gameId: string) {
  return (
    <QueryClientProvider client={qc}>
      <LeaderboardPanel gameId={gameId} />
    </QueryClientProvider>
  )
}

describe('LeaderboardPanel', () => {
  beforeEach(() => {
    vi.mocked(leaderboard.get).mockReset()
    vi.mocked(leaderboard.get).mockResolvedValue([entry])
  })

  it('shows games, wins, losses, draws and win rate for each player', async () => {
    render(panel(newClient(), 'tictactoe'))

    expect(await screen.findByTestId('leaderboard-games-p1')).toHaveTextContent('7')
    expect(screen.getByTestId('leaderboard-wins-p1')).toHaveTextContent('4')
    expect(screen.getByTestId('leaderboard-losses-p1')).toHaveTextContent('2')
    expect(screen.getByTestId('leaderboard-draws-p1')).toHaveTextContent('1')
    // 4 of 7 games won.
    expect(screen.getByTestId('leaderboard-winrate-p1')).toHaveTextContent('57%')
  })

  it('computes win rate over W + L + D, not games played', async () => {
    // games_played can count rated games from before the counts existed.
    vi.mocked(leaderboard.get).mockResolvedValue([
      { ...entry, games_played: 100, wins: 1, losses: 1, draws: 0 },
    ])
    render(panel(newClient(), 'tictactoe'))
    expect(await screen.findByTestId('leaderboard-winrate-p1')).toHaveTextContent('50%')
  })

  it('renders each avatar from the entry without a profile request', async () => {
    const profile = vi.spyOn(players, 'profile')
    const spec = defaultAvatarSpec('custom-face')
    vi.mocked(leaderboard.get).mockResolvedValue([
      { ...entry, avatar: spec },
      { ...entry, rank: 2, player_id: 'p2', username: 'bob' },
    ])
    render(panel(newClient(), 'tictactoe'))

    expect(await screen.findByTestId('avatar-p1')).toHaveAttribute('src', avatarDataUri(spec))
    // No avatar in the entry (user-service was down): the default, still no request.
    expect(screen.getByTestId('avatar-p2')).toHaveAttribute(
      'src',
      avatarDataUri(defaultAvatarSpec('p2')),
    )
    await new Promise(r => setTimeout(r, 0))
    expect(profile).not.toHaveBeenCalled()
    profile.mockRestore()
  })

  it('names the short column headers for screen readers', async () => {
    render(panel(newClient(), 'tictactoe'))

    await screen.findByTestId('leaderboard-table')
    for (const name of ['Wins', 'Losses', 'Draws', 'Win rate', 'Games played']) {
      expect(screen.getByRole('columnheader', { name })).toBeInTheDocument()
    }
  })

  it('refetches a board cached moments ago when it is shown again', async () => {
    // The board was empty when last fetched, before the player's fifth
    // ranked game.
    const qc = newClient()
    qc.setQueryData(keys.leaderboard('tictactoe', false), [])

    render(panel(qc, 'tictactoe'))

    expect(await screen.findByTestId('leaderboard-table')).toBeInTheDocument()
    expect(leaderboard.get).toHaveBeenCalledWith('tictactoe', 20, false)
  })

  it('refetches when switching to a game whose board is cached', async () => {
    const qc = newClient()
    qc.setQueryData(keys.leaderboard('tictactoe', false), [])
    qc.setQueryData(keys.leaderboard('rootaccess', false), [])

    const { rerender } = render(panel(qc, 'rootaccess'))
    rerender(panel(qc, 'tictactoe'))

    expect(await screen.findByTestId('leaderboard-table')).toBeInTheDocument()
    expect(leaderboard.get).toHaveBeenCalledWith('tictactoe', 20, false)
  })
})
