import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { z } from '@/lib/zod'

// Stub telemetry so it's a no-op — tracer.startActiveSpan calls the callback
// immediately. Span names and attributes are recorded for the span tests.
const spans = vi.hoisted(() => ({ names: [] as string[], attrs: [] as Record<string, unknown>[] }))
vi.mock('../telemetry', () => ({
  tracer: {
    startActiveSpan: (name: string, _opts: unknown, fn: (span: unknown) => unknown) => {
      spans.names.push(name)
      return fn({
        setAttributes: (a: Record<string, unknown>) => spans.attrs.push(a),
        setAttribute: vi.fn(),
        setStatus: vi.fn(),
        recordException: vi.fn(),
        end: vi.fn(),
      })
    },
  },
  emitErrorLog: vi.fn(),
}))

// Stub OpenTelemetry API propagation
vi.mock('@opentelemetry/api', () => ({
  SpanKind: { CLIENT: 1 },
  SpanStatusCode: { OK: 0, ERROR: 1 },
  context: { active: vi.fn() },
  propagation: { inject: vi.fn() },
}))

import {
  ApiError,
  auth,
  IDEMPOTENCY_HEADER,
  request,
  resetRateLimitNotifyForTests,
  SchemaError,
  setRateLimitHandler,
  validatedRequest,
  withIdempotencyKey,
} from '../api'
import { resetAuthRefreshForTests } from '../authRefresh'

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

let mockFetch: ReturnType<typeof vi.fn>

beforeEach(() => {
  resetAuthRefreshForTests()
  localStorage.clear()
  mockFetch = vi.fn()
  vi.stubGlobal('fetch', mockFetch)

  // Intercept window.location.href assignments
  Object.defineProperty(window, 'location', {
    value: { href: '', protocol: 'https:', host: 'example.com' },
    writable: true,
    configurable: true,
  })
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

function jsonResponse(body: unknown, status = 200, headers?: Record<string, string>) {
  const h = new Headers({ 'content-type': 'application/json', ...headers })
  return new Response(JSON.stringify(body), { status, headers: h })
}

function emptyResponse(status: number) {
  return new Response(null, {
    status,
    headers: { 'content-length': '0' },
  })
}

// ---------------------------------------------------------------------------
// request()
// ---------------------------------------------------------------------------

describe('request() spans', () => {
  it('names the span by the route template and records no ids', async () => {
    spans.names.length = 0
    spans.attrs.length = 0
    const id = '0b6f8a0e-1c2d-4e5f-8a9b-0c1d2e3f4a5b'
    mockFetch.mockResolvedValueOnce(emptyResponse(204))

    await request(`/rooms/${id}/leave?reason=x`, { method: 'POST' })

    expect(spans.names).toEqual(['POST /api/v1/rooms/{id}/leave'])
    expect(spans.attrs[0]).toMatchObject({ 'http.route': '/api/v1/rooms/{id}/leave' })
    expect(JSON.stringify(spans.attrs)).not.toContain(id)
    // The request itself still goes to the concrete path.
    expect(mockFetch).toHaveBeenCalledWith(`/api/v1/rooms/${id}/leave?reason=x`, expect.anything())
  })
})

describe('request()', () => {
  it('makes a GET request and returns JSON', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ name: 'Alice' }))

    const data = await request<{ name: string }>('/players/1')
    expect(data).toEqual({ name: 'Alice' })
    expect(mockFetch).toHaveBeenCalledWith(
      '/api/v1/players/1',
      expect.objectContaining({ credentials: 'include' }),
    )
  })

  it('makes a POST request with body', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ id: '123' }, 201))

    const data = await request<{ id: string }>('/rooms', {
      method: 'POST',
      body: JSON.stringify({ game: 'tictactoe' }),
    })
    expect(data).toEqual({ id: '123' })
  })

  it('returns undefined for 204 No Content', async () => {
    mockFetch.mockResolvedValueOnce(emptyResponse(204))

    const data = await request<void>('/rooms/1/leave', { method: 'POST' })
    expect(data).toBeUndefined()
  })

  it('returns undefined for content-length: 0', async () => {
    mockFetch.mockResolvedValueOnce(emptyResponse(200))

    const data = await request<void>('/ping')
    expect(data).toBeUndefined()
  })

  it('throws ApiError on 400', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ error: 'invalid input' }, 400))

    await expect(request('/rooms', { method: 'POST' })).rejects.toThrow(ApiError)
    try {
      await request('/rooms', { method: 'POST' })
    } catch (e) {
      // Need a fresh call since the first already threw
    }
  })

  it('throws ApiError with correct status and message', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ error: 'not found' }, 404))

    try {
      await request('/rooms/999')
      expect.unreachable('should have thrown')
    } catch (e) {
      expect(e).toBeInstanceOf(ApiError)
      expect((e as ApiError).status).toBe(404)
      expect((e as ApiError).message).toBe('not found')
    }
  })

  it('throws ApiError on 500', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ error: 'db down' }, 500))

    await expect(request('/health')).rejects.toThrow(ApiError)
  })

  it('redirects to /rate-limited on 429', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ error: 'too many requests' }, 429))

    await expect(request('/rooms')).rejects.toThrow(ApiError)
    expect(window.location.href).toBe('/rate-limited')
  })

  it('toasts a per-action rate_limited 429 with Retry-After instead of redirecting', async () => {
    resetRateLimitNotifyForTests()
    const handler = vi.fn()
    setRateLimitHandler(handler)
    mockFetch.mockResolvedValueOnce(
      jsonResponse({ error: 'rate_limited' }, 429, { 'Retry-After': '42' }),
    )

    await expect(request('/players/x/friends/y', { method: 'POST' })).rejects.toMatchObject({
      status: 429,
      message: 'rate_limited',
    })
    expect(window.location.href).toBe('')
    expect(handler).toHaveBeenCalledWith(42)
    setRateLimitHandler(null)
  })

  it('does not redirect on a match-service queue ban 429', async () => {
    mockFetch.mockResolvedValueOnce(
      jsonResponse({ error: 'queue ban active', retry_after_secs: 300 }, 429),
    )

    await expect(request('/queue', { method: 'POST' })).rejects.toMatchObject({
      status: 429,
      message: 'queue ban active',
    })
    expect(window.location.href).toBe('')
  })

  it('does not redirect on the feedback budget 429', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ error: 'feedback_rate_limited' }, 429))

    await expect(request('/players/p/feedback', { method: 'POST' })).rejects.toMatchObject({
      status: 429,
      message: 'feedback_rate_limited',
    })
    expect(window.location.href).toBe('')
  })

  it('does not redirect when the GIF search budget is spent', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ error: 'gif_search_busy' }, 429))

    await expect(request('/dm/gifs?q=cat')).rejects.toMatchObject({
      status: 429,
      message: 'gif_search_busy',
    })
    expect(window.location.href).toBe('')
  })

  // --- 401 token refresh flow ---

  it('retries after successful token refresh on 401 token_expired', async () => {
    // First call: 401 with token_expired
    const expiredResponse = jsonResponse({ error: 'token_expired' }, 401)
    // Refresh call: success
    const refreshResponse = new Response(null, { status: 200 })
    // Retry call: success
    const successResponse = jsonResponse({ name: 'Alice' })

    mockFetch
      .mockResolvedValueOnce(expiredResponse) // initial request
      .mockResolvedValueOnce(refreshResponse) // POST /auth/refresh
      .mockResolvedValueOnce(successResponse) // retry

    const data = await request<{ name: string }>('/players/me')
    expect(data).toEqual({ name: 'Alice' })
    // 3 calls: original, refresh, retry
    expect(mockFetch).toHaveBeenCalledTimes(3)
    expect(mockFetch).toHaveBeenNthCalledWith(
      2,
      '/auth/refresh',
      expect.objectContaining({ method: 'POST' }),
    )
  })

  it('redirects to /login when refresh fails on 401 token_expired', async () => {
    const expiredResponse = jsonResponse({ error: 'token_expired' }, 401)
    const refreshFailResponse = new Response(null, { status: 401 })

    mockFetch.mockResolvedValueOnce(expiredResponse).mockResolvedValueOnce(refreshFailResponse)

    await expect(request('/players/me')).rejects.toThrow(ApiError)
    expect(window.location.href).toBe('/login')
  })

  it('refreshes on 401 session_revoked and redirects to /login when that fails', async () => {
    mockFetch
      .mockResolvedValueOnce(jsonResponse({ error: 'session_revoked' }, 401))
      .mockResolvedValueOnce(new Response(null, { status: 401 }))

    await expect(request('/players/me')).rejects.toThrow(ApiError)
    expect(mockFetch).toHaveBeenNthCalledWith(
      2,
      '/auth/refresh',
      expect.objectContaining({ method: 'POST' }),
    )
    expect(window.location.href).toBe('/login')
  })

  it('keeps the session when the refresh meets a signing outage', async () => {
    mockFetch
      .mockResolvedValueOnce(jsonResponse({ error: 'token_expired' }, 401))
      .mockResolvedValueOnce(jsonResponse({ error: 'signing_unavailable' }, 503))

    const err = await request('/players/me').catch(e => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 503, message: 'signing_unavailable' })
    expect(window.location.href).toBe('')
  })

  it.each([
    ['a 500', () => Promise.resolve(jsonResponse({ error: 'internal error' }, 500))],
    ['a 502', () => Promise.resolve(new Response('Bad Gateway', { status: 502 }))],
    ['a network error', () => Promise.reject(new TypeError('Failed to fetch'))],
  ])('keeps the player on the page when the refresh meets %s', async (_name, refresh) => {
    mockFetch
      .mockResolvedValueOnce(jsonResponse({ error: 'token_expired' }, 401))
      .mockImplementationOnce(refresh)

    const err = await request('/players/me').catch(e => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 503 })
    expect(window.location.href).toBe('')
  })

  it('throws ApiError on 401 without token_expired (no refresh attempt)', async () => {
    // 401 with a different error — should NOT trigger refresh
    mockFetch.mockResolvedValueOnce(jsonResponse({ error: 'unauthorized' }, 401))

    await expect(request('/admin')).rejects.toThrow(ApiError)
    // Only 1 fetch call — no refresh attempt
    expect(mockFetch).toHaveBeenCalledTimes(1)
  })

  it('re-throws network errors (fetch rejection)', async () => {
    mockFetch.mockRejectedValueOnce(new TypeError('Failed to fetch'))

    await expect(request('/rooms')).rejects.toThrow('Failed to fetch')
  })

  it('falls back to statusText when error body has no error field', async () => {
    const res = new Response('{}', {
      status: 403,
      statusText: 'Forbidden',
      headers: { 'content-type': 'application/json' },
    })
    mockFetch.mockResolvedValueOnce(res)

    try {
      await request('/admin')
      expect.unreachable('should have thrown')
    } catch (e) {
      expect(e).toBeInstanceOf(ApiError)
      expect((e as ApiError).message).toBe('Forbidden')
    }
  })
})

// ---------------------------------------------------------------------------
// validatedRequest()
// ---------------------------------------------------------------------------

describe('validatedRequest()', () => {
  const playerSchema = z.object({
    id: z.string(),
    username: z.string(),
  })

  it('returns validated data on success', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ id: 'p1', username: 'Alice' }))

    const data = await validatedRequest(playerSchema, '/players/p1')
    expect(data).toEqual({ id: 'p1', username: 'Alice' })
  })

  it('strips extra fields (Zod default behavior)', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ id: 'p1', username: 'Alice', extra: true }))

    const data = await validatedRequest(playerSchema, '/players/p1')
    // Zod strips extra fields by default
    expect(data).toEqual({ id: 'p1', username: 'Alice' })
  })

  it('throws SchemaError on invalid response data', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ id: 123, username: null }))

    await expect(validatedRequest(playerSchema, '/players/p1')).rejects.toThrow(SchemaError)
  })

  it('SchemaError includes details in dev mode', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ id: 123 }))

    try {
      await validatedRequest(playerSchema, '/players/p1')
      expect.unreachable('should have thrown')
    } catch (e) {
      expect(e).toBeInstanceOf(SchemaError)
      const se = e as SchemaError
      expect(se.details).toBeDefined()
      expect(se.details!.length).toBeGreaterThan(0)
      expect(se.message).toContain('/players/p1')
    }
  })

  it('propagates ApiError from failed request', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ error: 'not found' }, 404))

    await expect(validatedRequest(playerSchema, '/players/p1')).rejects.toThrow(ApiError)
  })
})

// ---------------------------------------------------------------------------
// ApiError / SchemaError classes
// ---------------------------------------------------------------------------

describe('ApiError', () => {
  it('has status and message properties', () => {
    const e = new ApiError(404, 'not found')
    expect(e.status).toBe(404)
    expect(e.message).toBe('not found')
    expect(e).toBeInstanceOf(Error)
  })
})

describe('SchemaError', () => {
  it('has name set to SchemaError', () => {
    const e = new SchemaError('validation failed')
    expect(e.name).toBe('SchemaError')
    expect(e).toBeInstanceOf(Error)
  })

  it('stores details array', () => {
    const e = new SchemaError('fail', ['id: Expected string', 'username: Required'])
    expect(e.details).toEqual(['id: Expected string', 'username: Required'])
  })

  it('details is undefined when not provided', () => {
    const e = new SchemaError('fail')
    expect(e.details).toBeUndefined()
  })
})

// ---------------------------------------------------------------------------
// Idempotency keys
// ---------------------------------------------------------------------------

describe('withIdempotencyKey()', () => {
  it('adds a fresh key per call and keeps other headers', () => {
    const a = withIdempotencyKey({ method: 'POST', headers: { 'X-Test': '1' } })
    const b = withIdempotencyKey({ method: 'POST' })
    const ha = a.headers as Record<string, string>
    const hb = b.headers as Record<string, string>
    expect(ha['X-Test']).toBe('1')
    expect(ha[IDEMPOTENCY_HEADER]).toMatch(/^[0-9a-f-]{36}$/)
    expect(hb[IDEMPOTENCY_HEADER]).not.toBe(ha[IDEMPOTENCY_HEADER])
  })
})

describe('request() with an Idempotency-Key', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  const keyOf = (call: unknown[]) =>
    ((call[1] as RequestInit).headers as Record<string, string>)[IDEMPOTENCY_HEADER]

  it('retries once with the same key after a network error', async () => {
    mockFetch
      .mockRejectedValueOnce(new TypeError('Failed to fetch'))
      .mockResolvedValueOnce(jsonResponse({ id: 'r1' }, 201))
    const p = request('/rooms', withIdempotencyKey({ method: 'POST', body: '{}' }))
    await vi.runAllTimersAsync()
    await expect(p).resolves.toEqual({ id: 'r1' })
    expect(mockFetch).toHaveBeenCalledTimes(2)
    expect(keyOf(mockFetch.mock.calls[1])).toBe(keyOf(mockFetch.mock.calls[0]))
  })

  it('retries once on 504 and on a 409 in progress', async () => {
    mockFetch
      .mockResolvedValueOnce(jsonResponse({}, 504))
      .mockResolvedValueOnce(jsonResponse({ ok: true }, 200))
      .mockResolvedValueOnce(jsonResponse({ error: 'idempotency_key_in_progress' }, 409))
      .mockResolvedValueOnce(jsonResponse({ ok: true }, 200))
    const first = request('/rooms/join', withIdempotencyKey({ method: 'POST', body: '{}' }))
    await vi.runAllTimersAsync()
    await expect(first).resolves.toEqual({ ok: true })
    const second = request('/rooms/join', withIdempotencyKey({ method: 'POST', body: '{}' }))
    await vi.runAllTimersAsync()
    await expect(second).resolves.toEqual({ ok: true })
    expect(mockFetch).toHaveBeenCalledTimes(4)
  })

  it('waits for a 409 in progress a few times, then reports it', async () => {
    const inProgress = () =>
      jsonResponse({ error: 'idempotency_key_in_progress' }, 409, { 'Retry-After': '1' })
    mockFetch
      .mockResolvedValueOnce(inProgress())
      .mockResolvedValueOnce(inProgress())
      .mockResolvedValueOnce(jsonResponse({ ok: true }, 200))
    const ok = request('/move', withIdempotencyKey({ method: 'POST', body: '{}' }))
    await vi.runAllTimersAsync()
    await expect(ok).resolves.toEqual({ ok: true })
    expect(mockFetch).toHaveBeenCalledTimes(3)

    mockFetch.mockReset()
    mockFetch.mockImplementation(async () => inProgress())
    const stuck = request('/move', withIdempotencyKey({ method: 'POST', body: '{}' }))
    const settled = expect(stuck).rejects.toBeInstanceOf(ApiError)
    await vi.runAllTimersAsync()
    await settled
    expect(mockFetch).toHaveBeenCalledTimes(5)
  })

  it('builds a UUID v4 without crypto.randomUUID', () => {
    vi.stubGlobal('crypto', { getRandomValues: (a: Uint8Array) => a.fill(0xab) })
    const key = (withIdempotencyKey({}).headers as Record<string, string>)[IDEMPOTENCY_HEADER]
    expect(key).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/)
  })

  it('does not retry other errors or requests without a key', async () => {
    mockFetch
      .mockResolvedValueOnce(jsonResponse({ error: 'already friends' }, 409))
      .mockRejectedValueOnce(new TypeError('Failed to fetch'))
    const keyed = request('/x', withIdempotencyKey({ method: 'POST', body: '{}' }))
    await expect(keyed).rejects.toBeInstanceOf(ApiError)
    await expect(request('/y', { method: 'POST', body: '{}' })).rejects.toThrow('Failed to fetch')
    expect(mockFetch).toHaveBeenCalledTimes(2)
  })
})

// ---------------------------------------------------------------------------
// auth.me()
// ---------------------------------------------------------------------------

describe('auth.me()', () => {
  it('refreshes an expired token once and retries /auth/me', async () => {
    const me = { id: 'p1', username: 'ada', role: 'player', is_bot: false, created_at: '' }
    mockFetch
      .mockResolvedValueOnce(jsonResponse({ error: 'token_expired' }, 401))
      .mockResolvedValueOnce(new Response(null, { status: 200 })) // POST /auth/refresh
      .mockResolvedValueOnce(jsonResponse(me))

    await expect(auth.me()).resolves.toEqual(me)
    expect(mockFetch.mock.calls.map(c => c[0])).toEqual(['/auth/me', '/auth/refresh', '/auth/me'])
  })

  it('throws 503 signing_unavailable when the refresh meets a signing outage', async () => {
    mockFetch
      .mockResolvedValueOnce(jsonResponse({ error: 'token_expired' }, 401))
      .mockResolvedValueOnce(jsonResponse({ error: 'signing_unavailable' }, 503))

    await expect(auth.me()).rejects.toMatchObject({ status: 503, message: 'signing_unavailable' })
    expect(mockFetch).toHaveBeenCalledTimes(2)
  })

  it('throws ApiError without redirecting when the refresh fails', async () => {
    mockFetch
      .mockResolvedValueOnce(jsonResponse({ error: 'token_expired' }, 401))
      .mockResolvedValueOnce(new Response(null, { status: 401 }))

    await expect(auth.me()).rejects.toBeInstanceOf(ApiError)
    expect(window.location.href).toBe('')
  })
})

// ---------------------------------------------------------------------------
// auth.capabilities()
// ---------------------------------------------------------------------------

describe('auth.logout()', () => {
  it('posts on the refresh cookie path so the fallback cookie is sent', async () => {
    mockFetch.mockResolvedValueOnce(new Response(null, { status: 204 }))
    await expect(auth.logout()).resolves.toBe(true)
    expect(mockFetch).toHaveBeenCalledWith(
      '/auth/refresh/logout',
      expect.objectContaining({ method: 'POST', credentials: 'include' }),
    )
  })

  it('counts a 401 (no session left) as signed out', async () => {
    mockFetch.mockResolvedValueOnce(new Response(null, { status: 401 }))
    await expect(auth.logout()).resolves.toBe(true)
  })

  it('reports a server error or a network error as not signed out', async () => {
    mockFetch.mockResolvedValueOnce(new Response(null, { status: 500 }))
    await expect(auth.logout()).resolves.toBe(false)
    mockFetch.mockRejectedValueOnce(new TypeError('Failed to fetch'))
    await expect(auth.logout()).resolves.toBe(false)
  })
})

describe('auth.capabilities()', () => {
  it('asks auth-service at /auth/me/capabilities, outside the /api/v1 base', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ canSeeDevtools: true }))

    await expect(auth.capabilities()).resolves.toEqual({ canSeeDevtools: true })
    expect(mockFetch).toHaveBeenCalledTimes(1)
    expect(mockFetch.mock.calls[0][0]).toBe('/auth/me/capabilities')
    expect(mockFetch.mock.calls[0][1]).toEqual({ credentials: 'include' })
  })

  it('refreshes an expired token once and retries', async () => {
    mockFetch
      .mockResolvedValueOnce(jsonResponse({ error: 'token_expired' }, 401))
      .mockResolvedValueOnce(new Response(null, { status: 200 })) // POST /auth/refresh
      .mockResolvedValueOnce(jsonResponse({ canSeeDevtools: false }))

    await expect(auth.capabilities()).resolves.toEqual({ canSeeDevtools: false })
    expect(mockFetch.mock.calls.map(c => c[0])).toEqual([
      '/auth/me/capabilities',
      '/auth/refresh',
      '/auth/me/capabilities',
    ])
  })

  it('throws ApiError without redirecting when the caller is signed out', async () => {
    mockFetch
      .mockResolvedValueOnce(jsonResponse({ error: 'token_expired' }, 401))
      .mockResolvedValueOnce(new Response(null, { status: 401 })) // refresh fails

    await expect(auth.capabilities()).rejects.toBeInstanceOf(ApiError)
    expect(window.location.href).toBe('')
  })

  it('rejects a response that does not match the schema', async () => {
    mockFetch.mockResolvedValueOnce(jsonResponse({ canSeeDevtools: 'yes' }))

    await expect(auth.capabilities()).rejects.toBeInstanceOf(SchemaError)
  })
})
