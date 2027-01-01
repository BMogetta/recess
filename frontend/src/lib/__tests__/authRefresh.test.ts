import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  isSigningUnavailable,
  onSigningStatus,
  refreshSession,
  refreshSessionResult,
  resetAuthRefreshForTests,
  type SigningEvent,
} from '../authRefresh'

// --- Fakes -------------------------------------------------------------------

/** In-memory BroadcastChannel shared by every instance with the same name. */
class FakeChannel {
  static all: FakeChannel[] = []
  onmessage: ((e: { data: unknown }) => void) | null = null
  sent: unknown[] = []
  constructor(public name: string) {
    FakeChannel.all.push(this)
  }
  postMessage(data: unknown) {
    this.sent.push(data)
  }
  close() {}
  /** Delivers a message as if another tab had posted it. */
  static fromPeer(data: unknown) {
    for (const ch of FakeChannel.all) ch.onmessage?.({ data })
  }
}

/** Web Locks with one exclusive queue per name, like the real API. */
function fakeLocks() {
  const tails = new Map<string, Promise<unknown>>()
  return {
    request: vi.fn((name: string, cb: () => Promise<unknown>) => {
      const prev = tails.get(name) ?? Promise.resolve()
      const run = prev.then(cb, cb)
      tails.set(
        name,
        run.catch(() => {}),
      )
      return run
    }),
  }
}

let mockFetch: ReturnType<typeof vi.fn>

beforeEach(() => {
  resetAuthRefreshForTests()
  FakeChannel.all = []
  localStorage.clear()
  mockFetch = vi.fn().mockResolvedValue({ ok: true })
  vi.stubGlobal('fetch', mockFetch)
  vi.stubGlobal('BroadcastChannel', FakeChannel)
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  resetAuthRefreshForTests()
})

function stubLocks(locks: ReturnType<typeof fakeLocks> | undefined) {
  vi.stubGlobal('navigator', { ...navigator, locks })
}

// --- Tests -------------------------------------------------------------------

describe('refreshSession', () => {
  it('makes one network call for concurrent callers in the tab', async () => {
    stubLocks(fakeLocks())
    const results = await Promise.all([refreshSession(), refreshSession(), refreshSession()])

    expect(results).toEqual([true, true, true])
    expect(mockFetch).toHaveBeenCalledTimes(1)
    expect(mockFetch).toHaveBeenCalledWith(
      '/auth/refresh',
      expect.objectContaining({ method: 'POST', credentials: 'include' }),
    )
  })

  it('runs inside the shared Web Lock', async () => {
    const locks = fakeLocks()
    stubLocks(locks)
    await refreshSession()
    expect(locks.request).toHaveBeenCalledWith('recess-auth-refresh', expect.any(Function))
  })

  it('skips the network call when another tab just refreshed', async () => {
    stubLocks(fakeLocks())
    // Another tab finished a refresh while this one waited for the lock.
    localStorage.setItem('recess-auth-refresh', JSON.stringify({ ok: true, at: Date.now() }))

    expect(await refreshSession()).toBe(true)
    expect(mockFetch).not.toHaveBeenCalled()
  })

  it('asks the server when forced, even right after a peer refresh', async () => {
    stubLocks(fakeLocks())
    localStorage.setItem('recess-auth-refresh', JSON.stringify({ ok: true, at: Date.now() }))
    mockFetch.mockResolvedValue({ ok: false })

    expect(await refreshSession({ force: true })).toBe(false)
    expect(mockFetch).toHaveBeenCalledTimes(1)
  })

  it('aborts a stalled refresh so the lock is released', async () => {
    vi.useFakeTimers()
    stubLocks(fakeLocks())
    mockFetch.mockImplementation(
      (_url: string, init: RequestInit) =>
        new Promise((_resolve, reject) => {
          init.signal?.addEventListener('abort', () => reject(new Error('aborted')))
        }),
    )
    const pending = refreshSessionResult()
    await vi.advanceTimersByTimeAsync(10_000)
    // A timeout is not a lost session: the refresh token is still valid.
    expect(await pending).toBe('unavailable')
  })

  it('learns a peer success from the BroadcastChannel too', async () => {
    stubLocks(fakeLocks())
    await refreshSession() // creates the channel
    mockFetch.mockClear()
    localStorage.clear()

    FakeChannel.fromPeer({ type: 'refreshed', ok: true })
    expect(await refreshSession()).toBe(true)
    expect(mockFetch).not.toHaveBeenCalled()
  })

  it('still refreshes when the peer refresh failed', async () => {
    stubLocks(fakeLocks())
    localStorage.setItem('recess-auth-refresh', JSON.stringify({ ok: false, at: Date.now() }))

    expect(await refreshSession()).toBe(true)
    expect(mockFetch).toHaveBeenCalledTimes(1)
  })

  it('announces its result to other tabs', async () => {
    stubLocks(fakeLocks())
    mockFetch.mockResolvedValue({ ok: false, status: 401 })

    expect(await refreshSession()).toBe(false)
    expect(FakeChannel.all[0].sent).toEqual([
      { type: 'refreshing' },
      { type: 'refreshed', ok: false },
    ])
    expect(JSON.parse(localStorage.getItem('recess-auth-refresh') ?? '{}').ok).toBe(false)
  })

  it('resolves false on a network error', async () => {
    stubLocks(fakeLocks())
    mockFetch.mockRejectedValue(new Error('offline'))
    expect(await refreshSession()).toBe(false)
  })

  it.each([401, 403])('reports a %i as a lost session', async status => {
    stubLocks(fakeLocks())
    mockFetch.mockResolvedValue({ ok: false, status })
    expect(await refreshSessionResult()).toBe('failed')
    expect(isSigningUnavailable()).toBe(false)
  })

  describe('BroadcastChannel fallback (no Web Locks)', () => {
    it('waits for an announced peer refresh instead of refreshing', async () => {
      stubLocks(undefined)
      await refreshSession() // creates the channel
      mockFetch.mockClear()
      localStorage.clear()

      FakeChannel.fromPeer({ type: 'refreshing' })
      const pending = refreshSession()
      await Promise.resolve()
      FakeChannel.fromPeer({ type: 'refreshed', ok: true })

      expect(await pending).toBe(true)
      expect(mockFetch).not.toHaveBeenCalled()
    })

    it('refreshes itself when the announced peer never answers', async () => {
      vi.useFakeTimers()
      stubLocks(undefined)
      await refreshSession()
      mockFetch.mockClear()
      localStorage.clear()

      FakeChannel.fromPeer({ type: 'refreshing' })
      const pending = refreshSession()
      await vi.advanceTimersByTimeAsync(10_000)

      expect(await pending).toBe(true)
      expect(mockFetch).toHaveBeenCalledTimes(1)
    })

    it('refreshes directly when no peer is refreshing', async () => {
      stubLocks(undefined)
      expect(await refreshSession()).toBe(true)
      expect(mockFetch).toHaveBeenCalledTimes(1)
    })
  })

  it('works with neither Web Locks nor BroadcastChannel', async () => {
    stubLocks(undefined)
    vi.stubGlobal('BroadcastChannel', undefined)
    const results = await Promise.all([refreshSession(), refreshSession()])
    expect(results).toEqual([true, true])
    expect(mockFetch).toHaveBeenCalledTimes(1)
  })
})

describe('signing outage', () => {
  const unavailable = () =>
    Promise.resolve(
      new Response(JSON.stringify({ error: 'signing_unavailable' }), {
        status: 503,
        headers: { 'Content-Type': 'application/json' },
      }),
    )

  function recordEvents() {
    const events: SigningEvent[] = []
    onSigningStatus(e => events.push(e))
    return events
  }

  it('reports unavailable, not failed, for 503 signing_unavailable', async () => {
    stubLocks(fakeLocks())
    mockFetch.mockImplementation(unavailable)
    const events = recordEvents()

    expect(await refreshSessionResult()).toBe('unavailable')
    expect(isSigningUnavailable()).toBe(true)
    expect(events).toEqual(['unavailable'])
  })

  it.each([
    ['a 500', () => Promise.resolve(new Response('{"error":"internal error"}', { status: 500 }))],
    ['a 502 from the proxy', () => Promise.resolve(new Response('Bad Gateway', { status: 502 }))],
    [
      'another 503',
      () => Promise.resolve(new Response('{"error":"maintenance"}', { status: 503 })),
    ],
    ['a network error', () => Promise.reject(new TypeError('Failed to fetch'))],
  ])('keeps the session and retries after %s', async (_name, answer) => {
    vi.useFakeTimers()
    vi.spyOn(Math, 'random').mockReturnValue(0)
    stubLocks(fakeLocks())
    mockFetch.mockImplementation(answer)
    const events = recordEvents()

    expect(await refreshSessionResult()).toBe('unavailable')
    expect(isSigningUnavailable()).toBe(true)

    mockFetch.mockResolvedValue({ ok: true })
    await vi.advanceTimersByTimeAsync(5000)
    expect(mockFetch).toHaveBeenCalledTimes(2)
    expect(events).toEqual(['unavailable', 'recovered'])
  })

  it('retries with growing delays and reports recovery', async () => {
    vi.useFakeTimers()
    vi.spyOn(Math, 'random').mockReturnValue(0)
    stubLocks(fakeLocks())
    mockFetch.mockImplementation(unavailable)
    const events = recordEvents()

    expect(await refreshSession()).toBe(false)
    expect(mockFetch).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(4999)
    expect(mockFetch).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(mockFetch).toHaveBeenCalledTimes(2)

    // Second retry waits twice as long.
    await vi.advanceTimersByTimeAsync(9999)
    expect(mockFetch).toHaveBeenCalledTimes(2)
    mockFetch.mockResolvedValue({ ok: true })
    await vi.advanceTimersByTimeAsync(1)
    expect(mockFetch).toHaveBeenCalledTimes(3)

    expect(events).toEqual(['unavailable', 'recovered'])
    expect(isSigningUnavailable()).toBe(false)

    // No more retries once recovered.
    await vi.advanceTimersByTimeAsync(120_000)
    expect(mockFetch).toHaveBeenCalledTimes(3)
  })

  it('retries an unknown outcome inside the grace window, then backs off', async () => {
    vi.useFakeTimers()
    vi.spyOn(Math, 'random').mockReturnValue(0)
    stubLocks(fakeLocks())
    mockFetch.mockRejectedValue(new TypeError('Failed to fetch'))

    await refreshSessionResult()
    await vi.advanceTimersByTimeAsync(1999)
    expect(mockFetch).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(mockFetch).toHaveBeenCalledTimes(2)
    // Only one quick retry per outage: the next one backs off from 5 s.
    await vi.advanceTimersByTimeAsync(4999)
    expect(mockFetch).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(1)
    expect(mockFetch).toHaveBeenCalledTimes(3)
  })

  it.each([400, 404])('reports a %i as a lost session, not a transient failure', async status => {
    stubLocks(fakeLocks())
    mockFetch.mockResolvedValue({ ok: false, status })
    expect(await refreshSessionResult()).toBe('failed')
    expect(isSigningUnavailable()).toBe(false)
  })

  it('caps the retry delay', async () => {
    vi.useFakeTimers()
    vi.spyOn(Math, 'random').mockReturnValue(0)
    stubLocks(fakeLocks())
    mockFetch.mockImplementation(unavailable)

    await refreshSession()
    // 5s, 10s, 20s, 40s, then 60s each.
    await vi.advanceTimersByTimeAsync(5000 + 10_000 + 20_000 + 40_000)
    expect(mockFetch).toHaveBeenCalledTimes(5)
    await vi.advanceTimersByTimeAsync(60_000)
    expect(mockFetch).toHaveBeenCalledTimes(6)
    await vi.advanceTimersByTimeAsync(60_000)
    expect(mockFetch).toHaveBeenCalledTimes(7)
  })

  it('reports signed_out when a retry is refused', async () => {
    vi.useFakeTimers()
    vi.spyOn(Math, 'random').mockReturnValue(0)
    stubLocks(fakeLocks())
    mockFetch.mockImplementation(unavailable)
    const events = recordEvents()

    await refreshSession()
    mockFetch.mockResolvedValue({ ok: false, status: 401 })
    await vi.advanceTimersByTimeAsync(5000)

    expect(events).toEqual(['unavailable', 'signed_out'])
    expect(isSigningUnavailable()).toBe(false)
    await vi.advanceTimersByTimeAsync(120_000)
    expect(mockFetch).toHaveBeenCalledTimes(2)
  })

  it('announces an outage once while it lasts', async () => {
    stubLocks(fakeLocks())
    mockFetch.mockImplementation(unavailable)
    const events = recordEvents()

    await refreshSession()
    await refreshSession()
    expect(events).toEqual(['unavailable'])
  })
})
