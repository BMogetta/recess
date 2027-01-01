import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from 'vitest'
import { ApiError, auth, DEFAULT_SETTINGS, playerSettings } from '@/lib/api'
import { SIGNING_UNAVAILABLE } from '@/lib/authRefresh'
import { Route } from '@/routes/__root'
import { useSettingsStore } from '@/stores/settingsStore'
import { useSocketStore } from '@/stores/socketStore'
import { useAppStore } from '@/stores/store'

vi.mock('@/lib/api', async importOriginal => {
  const actual = await importOriginal<typeof import('@/lib/api')>()
  return {
    ...actual,
    auth: { ...actual.auth, me: vi.fn() },
    playerSettings: { ...actual.playerSettings, get: vi.fn() },
  }
})

const ana = { id: 'p-ana', username: 'ana', role: 'player' as const, is_bot: false, created_at: '' }

/** Starts the root route's beforeLoad, as a navigation does. */
function boot(): Promise<void> {
  const beforeLoad = Route.options.beforeLoad as unknown as () => Promise<void>
  return beforeLoad()
}

/** Tracks whether a promise settled, without awaiting it. */
function track(p: Promise<void>) {
  const state = { done: false }
  void p.then(() => {
    state.done = true
  })
  return state
}

describe('root auth bootstrap', () => {
  let connectGateway: Mock<(url: string) => void>

  beforeEach(() => {
    vi.useFakeTimers()
    // No jitter: retry delays are exact.
    vi.spyOn(Math, 'random').mockReturnValue(0)
    localStorage.clear()
    connectGateway = vi.fn<(url: string) => void>()
    useSocketStore.setState({ connectGateway })
    useAppStore.setState({ player: null })
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS }, hydratedFor: null })
    vi.mocked(auth.me).mockReset()
    vi.mocked(playerSettings.get).mockReturnValue(new Promise(() => {}))
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('signs the player in when auth-service answers', async () => {
    vi.mocked(auth.me).mockResolvedValue(ana)
    await boot()
    expect(useAppStore.getState().player).toEqual(ana)
    expect(connectGateway).toHaveBeenCalledTimes(1)
  })

  it.each([
    ['a network error', new TypeError('Failed to fetch')],
    ['a 502 from the proxy', new ApiError(502, 'Bad Gateway')],
    ['a 500', new ApiError(500, 'internal_error')],
    ['a 429', new ApiError(429, 'rate_limited')],
  ])('keeps the player signed in and retries after %s', async (_name, failure) => {
    useAppStore.setState({ player: ana })
    vi.mocked(auth.me).mockRejectedValueOnce(failure).mockRejectedValueOnce(failure)
    vi.mocked(auth.me).mockResolvedValue(ana)

    const run = track(boot())
    await vi.advanceTimersByTimeAsync(0)
    expect(auth.me).toHaveBeenCalledTimes(1)
    expect(run.done).toBe(false)
    expect(useAppStore.getState().player).toEqual(ana)

    await vi.advanceTimersByTimeAsync(1000)
    expect(auth.me).toHaveBeenCalledTimes(2)
    expect(run.done).toBe(false)
    expect(useAppStore.getState().player).toEqual(ana)

    await vi.advanceTimersByTimeAsync(2000)
    expect(auth.me).toHaveBeenCalledTimes(3)
    expect(run.done).toBe(true)
    expect(useAppStore.getState().player).toEqual(ana)
    expect(connectGateway).toHaveBeenCalledTimes(1)
  })

  it('caps the retry delay', async () => {
    vi.mocked(auth.me).mockRejectedValue(new ApiError(503, 'Service Unavailable'))
    const run = track(boot())
    await vi.advanceTimersByTimeAsync(0)
    // 1 + 2 + 4 + 8 + 16 + 30 s: six retries.
    await vi.advanceTimersByTimeAsync(61_000)
    expect(auth.me).toHaveBeenCalledTimes(7)
    await vi.advanceTimersByTimeAsync(30_000)
    expect(auth.me).toHaveBeenCalledTimes(8)
    expect(run.done).toBe(false)
  })

  it.each([
    ['401', new ApiError(401, 'Session expired')],
    ['403', new ApiError(403, 'forbidden')],
  ])('signs the player out on %s without retrying', async (_name, failure) => {
    useAppStore.setState({ player: ana })
    vi.mocked(auth.me).mockRejectedValue(failure)
    await boot()
    expect(useAppStore.getState().player).toBeNull()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(auth.me).toHaveBeenCalledTimes(1)
    expect(connectGateway).not.toHaveBeenCalled()
  })

  it('leaves a signing outage to the login page and the background refresh', async () => {
    vi.mocked(auth.me).mockRejectedValue(new ApiError(503, SIGNING_UNAVAILABLE))
    await boot()
    expect(useAppStore.getState().player).toBeNull()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(auth.me).toHaveBeenCalledTimes(1)
  })
})
