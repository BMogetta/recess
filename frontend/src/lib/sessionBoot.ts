import { ApiError, auth, type Player } from './api'
import { isTransient, SIGNING_UNAVAILABLE } from './authRefresh'

/** First retry delay after a transient /auth/me failure. */
const ME_RETRY_BASE_MS = 1000
/** Backoff cap for /auth/me retries. */
const ME_RETRY_MAX_MS = 30_000
/** Retry delays are shortened by up to this share, at random, so clients spread out. */
const ME_RETRY_JITTER = 0.3

/**
 * True when a failed /auth/me says nothing about the session: a network
 * error, a timeout, the proxy's rate limit or a server error. 401 and 403
 * mean signed out.
 */
function isTransientMeFailure(err: unknown): boolean {
  if (!(err instanceof ApiError)) return true
  return isTransient(err.status)
}

function wait(ms: number): Promise<void> {
  return new Promise(resolve => setTimeout(resolve, ms))
}

/**
 * Loads the signed-in player on boot. Like a refresh (lib/authRefresh), a
 * transient failure does not sign the player out: it retries with capped
 * exponential backoff, while the splash stays up, until auth-service answers.
 * Resolves null when there is no session (401, 403), and also on a signing
 * outage met by the refresh (503 signing_unavailable): that refresh already
 * retries in the background and the login page explains it and returns to
 * the app once it works.
 */
export async function loadSessionPlayer(): Promise<Player | null> {
  for (let attempt = 0; ; attempt++) {
    try {
      return await auth.me()
    } catch (err) {
      if (err instanceof ApiError && err.message === SIGNING_UNAVAILABLE) return null
      if (!isTransientMeFailure(err)) return null
      const base = Math.min(ME_RETRY_BASE_MS * 2 ** attempt, ME_RETRY_MAX_MS)
      await wait(Math.round(base * (1 - ME_RETRY_JITTER * Math.random())))
    }
  }
}
