import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type {
  GetRatingHistoryResponse,
  ListPlayerGameStatsResponse,
} from '@/lib/schema-generated.zod'
import { PlayerStats } from '../PlayerStats'

const { mockApi } = vi.hoisted(() => ({
  mockApi: { games: vi.fn(), ratingHistory: vi.fn() },
}))

vi.mock('../api', async importOriginal => ({
  ...(await importOriginal<typeof import('../api')>()),
  playerStatsApi: mockApi,
}))

const GAMES: ListPlayerGameStatsResponse = {
  player_id: 'p1',
  games: [
    {
      game_id: 'rootaccess',
      games_played: 10,
      wins: 6,
      losses: 3,
      draws: 1,
      forfeits: 0,
      cooperative: 0,
      solo: 0,
      win_rate: 0.6,
      current_streak: 2,
      best_streak: 4,
    },
    {
      game_id: 'containmentprotocol',
      games_played: 3,
      wins: 0,
      losses: 0,
      draws: 0,
      forfeits: 0,
      cooperative: 3,
      solo: 0,
      current_streak: 0,
      best_streak: 0,
    },
  ],
}

const HISTORY: GetRatingHistoryResponse = {
  player_id: 'p1',
  game_id: 'rootaccess',
  start_rating: 1500,
  total: 12,
  points: [
    { session_id: 's1', created_at: '2026-12-01T10:00:00Z', rating: 1512 },
    { session_id: 's2', created_at: '2026-12-02T10:00:00Z', rating: 1504 },
    { session_id: 's3', created_at: '2026-12-03T10:00:00Z', rating: 1521 },
  ],
}

function renderStats() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={client}>
      <PlayerStats playerId='p1' />
    </QueryClientProvider>,
  )
}

describe('PlayerStats', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockApi.games.mockResolvedValue(GAMES)
    mockApi.ratingHistory.mockResolvedValue(HISTORY)
  })

  it('shows the most played game first with its record and streaks', async () => {
    renderStats()
    expect(await screen.findByTestId('player-stats-played')).toHaveTextContent('10')
    expect(screen.getByRole('region', { name: 'Stats by game' })).toBeInTheDocument()
    expect(screen.getByTestId('player-stats-winrate')).toHaveTextContent('60%')
    expect(screen.getByTestId('player-stats-current')).toHaveTextContent('2')
    expect(screen.getByTestId('player-stats-best')).toHaveTextContent('4')
    expect(screen.getByTestId('player-stats-game-rootaccess')).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    expect(mockApi.ratingHistory).toHaveBeenCalledWith('p1', 'rootaccess')
  })

  it('draws the rating history as a labelled image with a table fallback', async () => {
    renderStats()
    const chart = await screen.findByRole('img', { name: /from 1500 to 1521/ })
    expect(chart.tagName.toLowerCase()).toBe('svg')
    expect(chart.querySelector('path')?.getAttribute('d')).toMatch(/^M[\d.]+ [\d.]+ L/)

    const toggle = screen.getByRole('button', { name: 'Show as table' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(screen.getByTestId('rating-history-table').closest('[hidden]')).not.toBeNull()
    await userEvent.click(toggle)
    expect(toggle).toHaveAttribute('aria-expanded', 'true')

    const table = screen.getByRole('table')
    const rows = within(table).getAllByRole('row')
    // Header plus one row per point, newest first, numbered from the total.
    expect(rows).toHaveLength(4)
    const cells = (row: HTMLElement) => within(row).getAllByRole('cell')
    expect(cells(rows[1])[0]).toHaveTextContent(/^12$/)
    expect(cells(rows[1])[2]).toHaveTextContent(/^1521$/)
    expect(cells(rows[1])[3]).toHaveTextContent(/^\+17$/)
    expect(cells(rows[2])[3]).toHaveTextContent(/^-8$/)
    expect(cells(rows[3])[0]).toHaveTextContent(/^10$/)
    expect(cells(rows[3])[3]).toHaveTextContent(/^\+12$/)
  })

  it('switches games and shows no win rate for cooperative only games', async () => {
    mockApi.ratingHistory.mockImplementation((_: string, gameId: string) =>
      Promise.resolve(
        gameId === 'rootaccess' ? HISTORY : { ...HISTORY, game_id: gameId, points: [], total: 0 },
      ),
    )
    renderStats()
    await userEvent.click(await screen.findByTestId('player-stats-game-containmentprotocol'))
    expect(screen.getByTestId('player-stats-winrate')).toHaveTextContent('None')
    expect(screen.getByText(/cooperative games: 3/)).toBeInTheDocument()
    expect(await screen.findByTestId('rating-history-empty')).toBeInTheDocument()
    expect(mockApi.ratingHistory).toHaveBeenLastCalledWith('p1', 'containmentprotocol')
  })

  it('shows the solo figures apart, leaving the table record alone', async () => {
    mockApi.games.mockResolvedValue({
      player_id: 'p1',
      games: [{ ...GAMES.games[0], games_played: 14, solo: 4, best_solo_score: 48 }],
    })
    renderStats()
    expect(await screen.findByTestId('player-stats-solo')).toHaveTextContent('4')
    expect(screen.getByTestId('player-stats-best-solo')).toHaveTextContent('48')
    expect(screen.getByTestId('player-stats-played')).toHaveTextContent('14')
    expect(screen.getByTestId('player-stats-winrate')).toHaveTextContent('60%')
    expect(screen.getByText('Wins: 6, losses: 3, draws: 1')).toBeInTheDocument()
  })

  it('shows no solo figures for a game without solo runs', async () => {
    renderStats()
    expect(await screen.findByTestId('player-stats-played')).toBeInTheDocument()
    expect(screen.queryByTestId('player-stats-solo')).not.toBeInTheDocument()
    expect(screen.queryByTestId('player-stats-best-solo')).not.toBeInTheDocument()
  })

  it('says so when the player has no finished games', async () => {
    mockApi.games.mockResolvedValue({ player_id: 'p1', games: [] })
    renderStats()
    expect(await screen.findByTestId('player-stats-empty')).toBeInTheDocument()
    expect(mockApi.ratingHistory).not.toHaveBeenCalled()
  })

  it('reports a failed load', async () => {
    mockApi.games.mockRejectedValue(new Error('down'))
    renderStats()
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('Could not load'))
  })
})
