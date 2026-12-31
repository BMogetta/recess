import { useQuery } from '@tanstack/react-query'
import { useRef } from 'react'
import { keys } from '@/lib/queryClient'
import type { GetRatingHistoryResponse } from '@/lib/schema-generated.zod'
import { ratings } from '../api/ratings'

/** Rating change of a finished ranked game, as the match summary shows it. */
export type RatingChange =
  | { status: 'pending' }
  | { status: 'ready'; before: number; after: number }
  | { status: 'unavailable' }

interface Options {
  playerId: string
  gameId: string
  /** When the session started: a rating point at or after it belongs to this game. */
  startedAt: string | null | undefined
  /** Ranked, finished, and the viewer played in it. */
  enabled: boolean
}

/** rating-service rates the game asynchronously, so the first reads may miss it. */
const POLL_MS = 2000
const MAX_ATTEMPTS = 6

/** The newest rating point when it was written for this session, else null. */
function pointForSession(data: GetRatingHistoryResponse | undefined, startedAt: number) {
  const point = data?.points[data.points.length - 1]
  if (!point || Number.isNaN(startedAt)) return null
  return Date.parse(point.created_at) >= startedAt ? point : null
}

/**
 * Reads the viewer's rating change for a finished ranked game from their
 * rating history (the last point and the rating just before it). The
 * game_over event carries no rating, and rating-service applies it a moment
 * after the game ends, so it polls a few times and then gives up.
 */
export function useRatingChange({
  playerId,
  gameId,
  startedAt,
  enabled,
}: Options): RatingChange | null {
  const start = startedAt ? Date.parse(startedAt) : Number.NaN
  const on = enabled && !Number.isNaN(start)
  // Reads made for this session, successful or not.
  const attempts = useRef({ start, n: 0 })
  if (attempts.current.start !== start) attempts.current = { start, n: 0 }

  const query = useQuery({
    queryKey: [...keys.playerRatingHistory(playerId, gameId), startedAt ?? ''],
    queryFn: () => {
      attempts.current.n++
      return ratings.history(playerId, gameId, 1)
    },
    enabled: on,
    staleTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
    refetchInterval: q =>
      pointForSession(q.state.data, start) || attempts.current.n >= MAX_ATTEMPTS ? false : POLL_MS,
  })

  if (!on) return null
  const point = pointForSession(query.data, start)
  if (point && query.data) {
    return {
      status: 'ready',
      before: Math.round(query.data.start_rating),
      after: Math.round(point.rating),
    }
  }
  const gaveUp = attempts.current.n >= MAX_ATTEMPTS && query.fetchStatus === 'idle'
  return gaveUp ? { status: 'unavailable' } : { status: 'pending' }
}
