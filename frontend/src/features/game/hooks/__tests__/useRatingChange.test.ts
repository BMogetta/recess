import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { renderHook, waitFor } from '@testing-library/react'
import { createElement, type ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useRatingChange } from '../useRatingChange'

const mockHistory = vi.fn()

vi.mock('../../api/ratings', () => ({
  ratings: { history: (...args: unknown[]) => mockHistory(...args) },
}))

const STARTED = '2026-12-31T10:00:00Z'

function wrapper({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return createElement(QueryClientProvider, { client: qc }, children)
}

function history(createdAt: string, rating: number, start: number) {
  return {
    player_id: 'p1',
    game_id: 'borderwatch',
    start_rating: start,
    points: [{ created_at: createdAt, rating }],
    total: 3,
  }
}

beforeEach(() => mockHistory.mockReset())

describe('useRatingChange', () => {
  it('is off outside ranked and never asks', () => {
    const { result } = renderHook(
      () =>
        useRatingChange({
          playerId: 'p1',
          gameId: 'borderwatch',
          startedAt: STARTED,
          enabled: false,
        }),
      { wrapper },
    )
    expect(result.current).toBeNull()
    expect(mockHistory).not.toHaveBeenCalled()
  })

  it('reports the change from the point written for this session', async () => {
    mockHistory.mockResolvedValue(history('2026-12-31T10:05:00Z', 1216.4, 1199.6))
    const { result } = renderHook(
      () =>
        useRatingChange({
          playerId: 'p1',
          gameId: 'borderwatch',
          startedAt: STARTED,
          enabled: true,
        }),
      { wrapper },
    )
    await waitFor(() =>
      expect(result.current).toEqual({ status: 'ready', before: 1200, after: 1216 }),
    )
    expect(mockHistory).toHaveBeenCalledWith('p1', 'borderwatch', 1)
  })

  it('stays pending while the newest point is from an earlier game', async () => {
    mockHistory.mockResolvedValue(history('2026-12-31T09:00:00Z', 1200, 1190))
    const { result } = renderHook(
      () =>
        useRatingChange({
          playerId: 'p1',
          gameId: 'borderwatch',
          startedAt: STARTED,
          enabled: true,
        }),
      { wrapper },
    )
    await waitFor(() => expect(mockHistory).toHaveBeenCalled())
    expect(result.current).toEqual({ status: 'pending' })
  })
})
