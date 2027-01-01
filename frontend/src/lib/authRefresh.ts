/**
 * One access-token refresh at a time, across every tab of the browser.
 *
 * auth-service rotates the refresh token on every POST /auth/refresh and
 * treats a rotated token presented again as reuse, which revokes the whole
 * session family. All tabs share the same refresh cookie, so two tabs
 * refreshing at once would trip that detection (the server has a short
 * grace window, but it is a safety net, not the mechanism).
 *
 * Coordination, best available first:
 * 1. Web Locks: tabs queue on one named lock. Inside it a tab skips the
 *    network call when another tab refreshed successfully moments ago (the
 *    cookies it got are already shared).
 * 2. BroadcastChannel only: a tab announces "refreshing"; others that saw a
 *    recent announcement wait for its result instead of refreshing. Two tabs
 *    starting in the same instant both refresh and rely on the grace window.
 * 3. Neither: in-tab dedupe only.
 *
 * Transient failures: 408, 429, 5xx, a network error and a timeout do not
 * sign the player out; every other non-OK answer (401 and 403 in practice)
 * does. The server signs and checks everything before it rotates the
 * token, so a failure it reports (503 signing_unavailable) leaves the token
 * valid for any later retry. A lost answer (timeout, network error, a proxy
 * 502/504, a failed commit) may hide a rotation that did happen: the old
 * token then only works within the server's 10 s grace window, so the
 * first retry after such a failure comes quickly. This module marks refresh
 * as unavailable, tells its listeners, and retries the refresh with capped
 * exponential backoff until it succeeds or really fails.
 */

const LOCK_NAME = 'recess-auth-refresh'
const CHANNEL_NAME = 'recess-auth'
const STORAGE_KEY = 'recess-auth-refresh'

/** A peer refresh this recent left fresh cookies behind: reuse its result. */
const RECENT_PEER_MS = 5000
/** How long an unanswered "refreshing" announcement is trusted. */
const PEER_ANNOUNCE_MS = 10_000
/** How long to wait for an announced peer refresh before doing our own. */
const PEER_WAIT_MS = 10_000
/**
 * A stalled POST /auth/refresh would hold the cross-tab lock, and every
 * tab's recovery behind it, until the browser gives up: abort it instead.
 */
const REFRESH_TIMEOUT_MS = 10_000

/**
 * First retry delay after a failure whose outcome is unknown: well inside
 * the server's 10 s grace window for an exchanged refresh token.
 */
const UNKNOWN_OUTCOME_RETRY_MS = 2000
/** First retry delay after a transient refresh failure. */
const SIGNING_RETRY_BASE_MS = 5000
/** Backoff cap for refresh retries. */
const SIGNING_RETRY_MAX_MS = 60_000
/** Retry delays are shortened by up to this share, at random, so tabs and players spread out. */
const SIGNING_RETRY_JITTER = 0.3

/** Error code auth-service sends while it cannot sign tokens. */
export const SIGNING_UNAVAILABLE = 'signing_unavailable'

/**
 * Outcome of a refresh: ok (valid access token now), unavailable (the
 * refresh could not complete right now, for example a signing outage, a 5xx
 * or a network error; the session is intact) or failed (signed out: 401 or
 * 403).
 */
export type RefreshResult = 'ok' | 'unavailable' | 'failed'

/**
 * Refresh status changes: unavailable when a refresh meets a transient
 * failure, recovered when a later refresh succeeds, signed_out when it fails
 * for good.
 */
export type SigningEvent = 'unavailable' | 'recovered' | 'signed_out'

type AuthMessage = { type: 'refreshing' } | { type: 'refreshed'; ok: boolean }

interface PeerResult {
  ok: boolean
  at: number
}

let channel: BroadcastChannel | null | undefined
let lastPeerResult: PeerResult | null = null
let peerRefreshingAt = 0
const peerWaiters = new Set<(ok: boolean) => void>()
let inflight: Promise<RefreshResult> | null = null
let signingUnavailable = false
let signingRetryAttempt = 0
/** The last refresh failed without the server saying the token was kept. */
let lastOutcomeUnknown = false
/** The quick retry after an unknown outcome was spent in this outage. */
let quickRetryUsed = false
let signingRetryTimer: ReturnType<typeof setTimeout> | null = null
const signingListeners = new Set<(event: SigningEvent) => void>()

function getChannel(): BroadcastChannel | null {
  if (channel !== undefined) return channel
  channel = null
  if (typeof BroadcastChannel === 'undefined') return null
  try {
    const ch = new BroadcastChannel(CHANNEL_NAME)
    ch.onmessage = (e: MessageEvent<AuthMessage>) => handlePeerMessage(e.data)
    channel = ch
  } catch {
    channel = null
  }
  return channel
}

function handlePeerMessage(msg: AuthMessage | null | undefined) {
  if (!msg || typeof msg !== 'object') return
  if (msg.type === 'refreshing') {
    peerRefreshingAt = Date.now()
    return
  }
  if (msg.type === 'refreshed') {
    peerRefreshingAt = 0
    lastPeerResult = { ok: msg.ok === true, at: Date.now() }
    for (const resolve of peerWaiters) resolve(msg.ok === true)
    peerWaiters.clear()
  }
}

function readStoredResult(): PeerResult | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<PeerResult>
    if (typeof parsed.at !== 'number' || typeof parsed.ok !== 'boolean') return null
    return { ok: parsed.ok, at: parsed.at }
  } catch {
    return null
  }
}

function writeStoredResult(result: PeerResult) {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(result))
  } catch {
    // Storage blocked: the BroadcastChannel message still carries the result.
  }
}

/**
 * True when some tab (this one included) refreshed successfully just before
 * or after startedAt. localStorage is checked as well as the channel because
 * a peer's message can still be queued when this tab acquires the lock.
 */
function recentPeerSuccess(startedAt: number): boolean {
  const since = startedAt - RECENT_PEER_MS
  for (const r of [lastPeerResult, readStoredResult()]) {
    if (r?.ok && r.at >= since) return true
  }
  return false
}

/**
 * Answers that can pass on their own: a timeout, the proxy's rate limit and
 * server errors. Any other failure (401, 403) means the session is gone.
 */
export function isTransient(status: number): boolean {
  return status === 408 || status === 429 || status >= 500
}

async function isSigningUnavailable503(res: Response): Promise<boolean> {
  if (res.status !== 503) return false
  const body = (await res.json().catch(() => null)) as { error?: unknown } | null
  return body?.error === SIGNING_UNAVAILABLE
}

async function postRefresh(): Promise<RefreshResult> {
  const ch = getChannel()
  ch?.postMessage({ type: 'refreshing' } satisfies AuthMessage)
  let result: RefreshResult
  lastOutcomeUnknown = false
  const abort = new AbortController()
  const timer = setTimeout(() => abort.abort(), REFRESH_TIMEOUT_MS)
  try {
    const res = await fetch('/auth/refresh', {
      method: 'POST',
      credentials: 'include',
      signal: abort.signal,
    })
    if (res.ok) result = 'ok'
    else if (!isTransient(res.status)) result = 'failed'
    else {
      result = 'unavailable'
      // Only signing_unavailable is refused before anything changed.
      lastOutcomeUnknown = !(await isSigningUnavailable503(res))
    }
  } catch {
    // Network error or timeout: the server may have rotated the token.
    result = 'unavailable'
    lastOutcomeUnknown = true
  } finally {
    clearTimeout(timer)
  }
  const ok = result === 'ok'
  // Written before the lock is released so the next tab in line sees it.
  writeStoredResult({ ok, at: Date.now() })
  ch?.postMessage({ type: 'refreshed', ok } satisfies AuthMessage)
  return result
}

function refreshWithLock(
  locks: LockManager,
  startedAt: number,
  force: boolean,
): Promise<RefreshResult> {
  return locks.request(LOCK_NAME, async (): Promise<RefreshResult> => {
    // A failed peer refresh is not reused: this tab still tries, and a
    // revoked family answers 401 again without side effects.
    if (!force && recentPeerSuccess(startedAt)) return 'ok'
    return postRefresh()
  })
}

function waitForPeer(timeoutMs: number): Promise<boolean | null> {
  return new Promise(resolve => {
    const done = (ok: boolean | null) => {
      clearTimeout(timer)
      peerWaiters.delete(onResult)
      resolve(ok)
    }
    const onResult = (ok: boolean) => done(ok)
    const timer = setTimeout(() => done(null), timeoutMs)
    peerWaiters.add(onResult)
  })
}

async function refreshWithChannel(startedAt: number, force: boolean): Promise<RefreshResult> {
  if (!force && peerRefreshingAt && Date.now() - peerRefreshingAt < PEER_ANNOUNCE_MS) {
    if ((await waitForPeer(PEER_WAIT_MS)) === true) return 'ok'
  }
  if (!force && recentPeerSuccess(startedAt)) return 'ok'
  return postRefresh()
}

function emitSigning(event: SigningEvent) {
  for (const listener of [...signingListeners]) listener(event)
}

function scheduleSigningRetry() {
  if (signingRetryTimer) return
  let base: number
  if (lastOutcomeUnknown && !quickRetryUsed) {
    // Retry inside the grace window in case the server did rotate.
    quickRetryUsed = true
    base = UNKNOWN_OUTCOME_RETRY_MS
  } else {
    base = Math.min(SIGNING_RETRY_BASE_MS * 2 ** signingRetryAttempt, SIGNING_RETRY_MAX_MS)
    signingRetryAttempt++
  }
  const delay = Math.round(base * (1 - SIGNING_RETRY_JITTER * Math.random()))
  signingRetryTimer = setTimeout(() => {
    signingRetryTimer = null
    void refreshSessionResult({ force: true })
  }, delay)
}

/** Updates the signing outage state from a refresh outcome. */
function trackSigning(result: RefreshResult) {
  if (result === 'unavailable') {
    const started = !signingUnavailable
    signingUnavailable = true
    if (started) emitSigning('unavailable')
    scheduleSigningRetry()
    return
  }
  if (!signingUnavailable) return
  signingUnavailable = false
  signingRetryAttempt = 0
  quickRetryUsed = false
  if (signingRetryTimer) clearTimeout(signingRetryTimer)
  signingRetryTimer = null
  emitSigning(result === 'ok' ? 'recovered' : 'signed_out')
}

/** True while refresh cannot complete (signing outage, 5xx, network) and a retry is pending. */
export function isSigningUnavailable(): boolean {
  return signingUnavailable
}

/**
 * Subscribes to signing status changes. Returns the unsubscribe function.
 * Listeners run synchronously when the refresh that changed the status ends.
 */
export function onSigningStatus(listener: (event: SigningEvent) => void): () => void {
  signingListeners.add(listener)
  return () => {
    signingListeners.delete(listener)
  }
}

export interface RefreshOptions {
  /**
   * Always ask the server, even right after another tab refreshed. Used for
   * 401 session_revoked: a peer's recent success says nothing about a
   * revoked family, and only /auth/refresh failing clears the cookies.
   */
  force?: boolean
}

/**
 * Refreshes the access token through POST /auth/refresh, coordinated across
 * tabs, and says how it ended. An unavailable result starts background
 * retries (see onSigningStatus); callers must not treat it as signed out.
 */
export function refreshSessionResult({
  force = false,
}: RefreshOptions = {}): Promise<RefreshResult> {
  if (inflight) return inflight
  const startedAt = Date.now()
  getChannel()
  const locks = typeof navigator !== 'undefined' ? navigator.locks : undefined
  const run =
    locks && typeof locks.request === 'function'
      ? refreshWithLock(locks, startedAt, force)
      : refreshWithChannel(startedAt, force)
  inflight = run
    .catch((): RefreshResult => 'failed')
    .then(result => {
      trackSigning(result)
      return result
    })
    .finally(() => {
      inflight = null
    })
  return inflight
}

/**
 * Refreshes the access token through POST /auth/refresh, coordinated across
 * tabs. Resolves true when this tab now holds a valid access token.
 */
export async function refreshSession(options: RefreshOptions = {}): Promise<boolean> {
  return (await refreshSessionResult(options)) === 'ok'
}

/** Clears module state. Tests only. */
export function resetAuthRefreshForTests() {
  channel?.close()
  channel = undefined
  lastPeerResult = null
  peerRefreshingAt = 0
  peerWaiters.clear()
  inflight = null
  signingUnavailable = false
  signingRetryAttempt = 0
  lastOutcomeUnknown = false
  quickRetryUsed = false
  if (signingRetryTimer) clearTimeout(signingRetryTimer)
  signingRetryTimer = null
  signingListeners.clear()
}
