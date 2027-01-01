// Cookie-backed HTTP client for the recess HTTP API, authenticated through
// the TEST_MODE-only /auth/test-login endpoint.
//
// Nothing happens at construction: the first call signs in, so the MCP
// server starts even when the stack is down. A 401 (the 15-minute access
// token expired, or the session was revoked) refreshes the session through
// /auth/refresh, or signs in again when the refresh is refused, and retries
// the request once.

import type { PlayerResolver } from './player.js'

export type ToolResult = {
  content: Array<{ type: 'text'; text: string }>
  isError?: boolean
}

export type ClientState = {
  base_url: string
  // The player the tools act as, or why it cannot be resolved yet.
  player_id: string | null
  player_error?: string
  signed_in: boolean
  // Successful sign-ins and refreshes since the server started.
  sign_ins: number
  refreshes: number
}

export type ApiClient = {
  // Calls the API as the current player and turns the answer into a tool
  // result. Never throws.
  callApi(path: string, init?: RequestInit): Promise<ToolResult>
  // The player the tools act as. Throws when it cannot be resolved.
  currentPlayer(): string
  // Switches to another test player (UUID or seed key) and signs in as them.
  loginAs(ref: string): Promise<string>
  state(): ClientState
}

export type ApiClientOptions = {
  baseUrl: string
  players: PlayerResolver
  // Injected so tests can assert the requests without a running stack.
  fetch?: typeof fetch
}

type Response_ = { status: number; headers: Headers; body: unknown }

export function createApiClient({ baseUrl, players, fetch: fetchImpl = fetch }: ApiClientOptions): ApiClient {
  const cookies = new Map<string, string>()
  // The player chosen with loginAs; undefined means the default player.
  let chosen: string | undefined
  // The player the cookies belong to.
  let signedInAs: string | undefined
  // Bumped on every sign-in and refresh, so a request that got a 401 with
  // older cookies retries without renewing them again.
  let generation = 0
  let signIns = 0
  let refreshes = 0
  // One sign-in or refresh at a time: two concurrent refreshes would present
  // the same refresh token twice, which auth-service treats as reuse.
  let renewing: Promise<void> | undefined

  // The default player is resolved on every call, not cached: a new seed
  // (new UUIDs after `make reset` and `make seed-test`) applies at once.
  function currentPlayer(): string {
    return chosen ?? players.defaultPlayer()
  }

  function captureSetCookie(headers: Headers): void {
    for (const line of headers.getSetCookie()) {
      const [pair, ...attrs] = line.split(';').map(s => s.trim())
      const i = pair.indexOf('=')
      if (i <= 0) continue
      const name = pair.slice(0, i)
      const value = pair.slice(i + 1)
      const expired = attrs.some(a => {
        const [k, v = ''] = a.split('=')
        if (k.toLowerCase() === 'max-age') return Number(v) <= 0
        if (k.toLowerCase() === 'expires') return Date.parse(v) <= Date.now()
        return false
      })
      if (value === '' || expired) cookies.delete(name)
      else cookies.set(name, value)
    }
  }

  async function request(path: string, init: RequestInit = {}): Promise<Response_> {
    const headers = new Headers(init.headers)
    if (cookies.size > 0) {
      headers.set('cookie', Array.from(cookies, ([k, v]) => `${k}=${v}`).join('; '))
    }
    if (init.body && !headers.has('content-type')) {
      headers.set('content-type', 'application/json')
    }
    let res: Response
    try {
      res = await fetchImpl(`${baseUrl}${path}`, { ...init, headers })
    } catch (e) {
      throw new Error(`Cannot reach ${baseUrl} (${describeFetchError(e)}). Is the stack up? Start it with \`make up-test\`.`)
    }
    captureSetCookie(res.headers)
    const text = await res.text()
    const contentType = res.headers.get('content-type') ?? ''
    let body: unknown = text
    if (contentType.includes('json') && text) {
      try {
        body = JSON.parse(text)
      } catch {
        /* keep the raw text */
      }
    }
    return { status: res.status, headers: res.headers, body }
  }

  async function signIn(playerId: string): Promise<void> {
    cookies.clear()
    signedInAs = undefined
    const res = await request(`/auth/test-login?player_id=${encodeURIComponent(playerId)}`)
    if (res.status !== 200 && res.status !== 204) {
      throw new Error(
        `test-login as ${playerId} failed (${res.status}): ${bodyText(res.body)}. ` +
          'auth-service must run with TEST_MODE=true (`make up-test`) and the player must be a seeded test player (`make seed-test`).',
      )
    }
    signedInAs = playerId
    generation++
    signIns++
  }

  function single(task: () => Promise<void>): Promise<void> {
    renewing ??= task().finally(() => {
      renewing = undefined
    })
    return renewing
  }

  async function ensureSignedIn(): Promise<void> {
    // Wait out a sign-in or refresh in flight (its failure belongs to the
    // call that started it). No await when none is, so the check below and
    // single() run in the same tick and never join another player's task.
    while (renewing) await renewing.catch(() => undefined)
    const playerId = currentPlayer()
    if (signedInAs === playerId) return
    await single(() => signIn(playerId))
  }

  // Renews the session after a 401 on a request sent with `seen`.
  async function renew(seen: number): Promise<void> {
    // Same wait as in ensureSignedIn.
    while (renewing) await renewing.catch(() => undefined)
    if (generation !== seen) return
    await single(async () => {
      const playerId = currentPlayer()
      if (signedInAs === playerId && cookies.size > 0) {
        const res = await request('/auth/refresh', { method: 'POST' })
        if (res.status === 200 || res.status === 204) {
          generation++
          refreshes++
          return
        }
      }
      // The refresh family is gone (expired, revoked, or the stack was
      // reset): a new test-login is the only way back.
      await signIn(playerId)
    })
  }

  async function callApi(path: string, init: RequestInit = {}): Promise<ToolResult> {
    try {
      await ensureSignedIn()
      const seen = generation
      const sentAs = signedInAs
      let res = await request(path, init)
      if (res.status === 401) {
        await renew(seen)
        // A login_as that finished meanwhile must not replay this call as
        // the other player (a move or a surrender for the wrong seat).
        if (signedInAs !== sentAs) {
          return errorResult({
            error: `The player changed from ${sentAs} to ${signedInAs} (login_as) while this call ran; it was not retried.`,
            status: 401,
            body: res.body,
          })
        }
        res = await request(path, init)
      }
      if (res.status >= 400) return errorResult(httpError(res))
      return textResult(res.body)
    } catch (e) {
      return errorResult({ error: e instanceof Error ? e.message : String(e) })
    }
  }

  async function loginAs(ref: string): Promise<string> {
    const playerId = players.resolve(ref)
    // Same wait as in ensureSignedIn.
    while (renewing) await renewing.catch(() => undefined)
    await single(() => signIn(playerId))
    chosen = playerId
    return playerId
  }

  function state(): ClientState {
    let playerId: string | null = null
    let playerError: string | undefined
    try {
      playerId = currentPlayer()
    } catch (e) {
      playerError = e instanceof Error ? e.message : String(e)
    }
    return {
      base_url: baseUrl,
      player_id: playerId,
      ...(playerError ? { player_error: playerError } : {}),
      signed_in: playerId !== null && signedInAs === playerId,
      sign_ins: signIns,
      refreshes,
    }
  }

  return { callApi, currentPlayer, loginAs, state }
}

// An HTTP error as the tool sees it. Retry-After (429 from the rate
// limiters, 409 from an idempotency key still in progress) is surfaced so
// the agent knows how long to wait.
function httpError(res: Response_): Record<string, unknown> {
  const out: Record<string, unknown> = { status: res.status }
  const retryAfter = res.headers.get('retry-after')
  if (retryAfter !== null) {
    const secs = Number(retryAfter)
    out.retry_after_secs = Number.isFinite(secs) ? secs : retryAfter
  }
  out.body = res.body
  return out
}

function describeFetchError(e: unknown): string {
  if (!(e instanceof Error)) return String(e)
  const cause = e.cause
  if (cause instanceof Error && 'code' in cause && typeof cause.code === 'string') return cause.code
  if (cause instanceof Error) return `${e.message}: ${cause.message}`
  return e.message
}

function bodyText(body: unknown): string {
  return typeof body === 'string' ? body : JSON.stringify(body)
}

export function textResult(data: unknown): ToolResult {
  return {
    content: [{ type: 'text', text: typeof data === 'string' ? data : JSON.stringify(data, null, 2) }],
  }
}

export function errorResult(data: unknown): ToolResult {
  return { ...textResult(data), isError: true }
}
