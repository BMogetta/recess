import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook, waitFor } from '@testing-library/react'
import { createElement, type ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useRatingChange } from '../useRatingChange'

const mockHistory = vi.fn()

vi.mock('../../api/ratings', () => ({
  ratings: { history: (...args: unknown[]) => mockHistory(...args) },
}))

const SESSION = 's-this'

function wrapper({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return createElement(QueryClientProvider, { client: qc }, children)
}

function history(start: number, points: [sessionId: string, rating: number][]) {
  return {
    player_id: 'p1',
    game_id: 'borderwatch',
    start_rating: start,
    points: points.map(([session_id, rating], i) => ({
      session_id,
      created_at: `2026-12-31T10:0${i}:00Z`,
      rating,
    })),
    total: 9,
  }
}

function render(enabled = true) {
  return renderHook(
    () => useRatingChange({ playerId: 'p1', gameId: 'borderwatch', sessionId: SESSION, enabled }),
    { wrapper },
  )
}

beforeEach(() => mockHistory.mockReset())

describe('useRatingChange', () => {
  it('is off outside ranked and never asks', () => {
    const { result } = render(false)
    expect(result.current).toBeNull()
    expect(mockHistory).not.toHaveBeenCalled()
  })

  it('reports the change from the point this session produced', async () => {
    mockHistory.mockResolvedValue(history(1199.6, [['s-this', 1216.4]]))
    const { result } = render()
    await waitFor(() =>
      expect(result.current).toEqual({ status: 'ready', before: 1200, after: 1216 }),
    )
    expect(mockHistory).toHaveBeenCalledWith('p1', 'borderwatch', 5)
  })

  it('takes the rating before from the previous point when the session is not the oldest', async () => {
    mockHistory.mockResolvedValue(
      history(1180, [
        ['s-old', 1190],
        ['s-this', 1205],
      ]),
    )
    const { result } = render()
    await waitFor(() =>
      expect(result.current).toEqual({ status: 'ready', before: 1190, after: 1205 }),
    )
  })

  it('finds the session even when a later game was rated after it', async () => {
    mockHistory.mockResolvedValue(
      history(1180, [
        ['s-this', 1195],
        ['s-next', 1188],
      ]),
    )
    const { result } = render()
    await waitFor(() =>
      expect(result.current).toEqual({ status: 'ready', before: 1180, after: 1195 }),
    )
  })

  it('stays pending while only other sessions are rated, however recent', async () => {
    const read = Promise.resolve(history(1190, [['s-rated-late', 1200]]))
    mockHistory.mockReturnValue(read)
    const { result } = render()
    await waitFor(() => expect(mockHistory).toHaveBeenCalled())
    // Let the read land before asserting, so the point was seen and rejected.
    await act(async () => {
      await read
    })
    expect(result.current).toEqual({ status: 'pending' })
  })

  it('says it could not load the change after the last attempt', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    try {
      mockHistory.mockResolvedValue(history(1190, [['s-other', 1200]]))
      const { result } = render()
      for (let i = 0; i < 8; i++) await vi.advanceTimersByTimeAsync(2000)
      await waitFor(() => expect(result.current).toEqual({ status: 'unavailable' }))
      expect(mockHistory).toHaveBeenCalledTimes(6)
    } finally {
      vi.useRealTimers()
    }
  })
})
