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
  /** The finished session: only the rating point it produced is shown. */
  sessionId: string
  /** Ranked, finished, and the viewer played in it. */
  enabled: boolean
}

/** rating-service rates the game asynchronously, so the first reads may miss it. */
const POLL_MS = 2000
const MAX_ATTEMPTS = 6
/**
 * Latest points read per attempt. More than one so the session's point is
 * still found when another game of the player was rated right after it.
 */
const HISTORY_WINDOW = 5

/** The rating before and after this session's point, or null when it is not in data. */
function changeForSession(data: GetRatingHistoryResponse | undefined, sessionId: string) {
  if (!data) return null
  const i = data.points.findIndex(p => p.session_id === sessionId)
  if (i < 0) return null
  const before = i > 0 ? data.points[i - 1].rating : data.start_rating
  return { before: Math.round(before), after: Math.round(data.points[i].rating) }
}

/**
 * Reads the viewer's rating change for a finished ranked game from their
 * latest rating history, matching the point by session id. The game_over
 * event carries no rating, and rating-service applies it a moment after the
 * game ends, so it polls a few times and then gives up.
 */
export function useRatingChange({
  playerId,
  gameId,
  sessionId,
  enabled,
}: Options): RatingChange | null {
  const on = enabled && sessionId !== '' && gameId !== ''
  // Reads made for this session, successful or not.
  const attempts = useRef({ sessionId, n: 0 })
  if (attempts.current.sessionId !== sessionId) attempts.current = { sessionId, n: 0 }

  const query = useQuery({
    queryKey: [...keys.playerRatingHistory(playerId, gameId), 'session', sessionId],
    queryFn: () => {
      attempts.current.n++
      return ratings.history(playerId, gameId, HISTORY_WINDOW)
    },
    enabled: on,
    staleTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
    refetchInterval: q =>
      changeForSession(q.state.data, sessionId) || attempts.current.n >= MAX_ATTEMPTS
        ? false
        : POLL_MS,
  })

  // Read before any early return: useQuery re-renders only on the fields a
  // render read, and the last read changes nothing but fetchStatus.
  const { data, fetchStatus } = query
  if (!on) return null
  const change = changeForSession(data, sessionId)
  if (change) return { status: 'ready', ...change }
  const gaveUp = attempts.current.n >= MAX_ATTEMPTS && fetchStatus === 'idle'
  return gaveUp ? { status: 'unavailable' } : { status: 'pending' }
}
