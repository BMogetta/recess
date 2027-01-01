import { ApiError, auth, type Player } from './api'
import { isTransient, refreshSessionResult, SIGNING_UNAVAILABLE } from './authRefresh'

/**
 * How loading the session on boot ended: signed in, signed out (401, 403 or
 * another final answer), or unavailable (auth-service could not answer now;
 * the session may well be intact).
 */
export type SessionBoot =
  { status: 'signed_in'; player: Player } | { status: 'signed_out' } | { status: 'unavailable' }

/**
 * True when a failed /auth/me says nothing about the session: a network
 * error, a timeout, the proxy's rate limit or a server error.
 */
function isTransientMeFailure(err: unknown): boolean {
  if (!(err instanceof ApiError)) return true
  return isTransient(err.status)
}

async function me(): Promise<SessionBoot | 'transient'> {
  try {
    return { status: 'signed_in', player: await auth.me() }
  } catch (err) {
    // The refresh behind /auth/me met an outage and already retries.
    if (err instanceof ApiError && err.message === SIGNING_UNAVAILABLE) {
      return { status: 'unavailable' }
    }
    return isTransientMeFailure(err) ? 'transient' : { status: 'signed_out' }
  }
}

/**
 * Loads the signed-in player on boot. A transient /auth/me failure does not
 * sign the player out: it goes through the token refresh, which treats
 * failures the same way (lib/authRefresh). When the refresh works, /auth/me
 * is asked again; when it cannot complete, the refresh marks sign-in as
 * unavailable and retries in the background, the login page explains it and
 * returns to the app once a retry works. Never waits for auth-service to
 * come back, so public pages still load during an outage.
 */
export async function loadSessionPlayer(): Promise<SessionBoot> {
  const first = await me()
  if (first !== 'transient') return first

  const refreshed = await refreshSessionResult()
  if (refreshed === 'failed') return { status: 'signed_out' }
  if (refreshed === 'unavailable') return { status: 'unavailable' }

  const second = await me()
  return second === 'transient' ? { status: 'unavailable' } : second
}
