import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { queryClient as appQueryClient, keys } from '@/lib/queryClient'
import type { LeaderboardEntry } from '@/lib/schema-generated.zod'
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
  games_played: 5,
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
