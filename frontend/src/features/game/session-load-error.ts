import { queryOptions } from '@tanstack/react-query'
import { ApiError } from '@/lib/api'
import { sessions } from '@/lib/api/sessions'
import { keys } from '@/lib/queryClient'

/** Why the game page could not load its session. */
export type SessionLoadErrorKind = 'forbidden' | 'not_found' | 'unavailable'

/**
 * Maps a failed session request to what the player can do about it: 403
 * means they may not watch the game, 404 that it does not exist, and
 * anything else (5xx, network, a bad response) that trying again may help.
 */
export function sessionLoadErrorKind(error: unknown): SessionLoadErrorKind {
  if (error instanceof ApiError) {
    if (error.status === 403) return 'forbidden'
    if (error.status === 404) return 'not_found'
  }
  return 'unavailable'
}

/**
 * Retry policy for the session read: a 4xx answer will not change on a
 * second try, so only server and network errors are retried, once.
 */
export function retrySessionLoad(failureCount: number, error: unknown): boolean {
  if (error instanceof ApiError && error.status >= 400 && error.status < 500) return false
  return failureCount < 1
}

/**
 * The game page's session read. Every observer of this key on the page
 * (route gate, loading gate, game) shares these options, so whichever one
 * fetches first applies the same retry and focus policy. WS events keep the
 * cache in sync, so it never goes stale on its own.
 */
export function gameSessionQuery(sessionId: string) {
  return queryOptions({
    queryKey: keys.session(sessionId),
    queryFn: () => sessions.get(sessionId),
    staleTime: Infinity,
    refetchOnWindowFocus: false,
    retry: retrySessionLoad,
  })
}
