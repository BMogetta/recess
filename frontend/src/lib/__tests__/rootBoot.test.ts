import { beforeEach, describe, expect, it, type Mock, vi } from 'vitest'
import { ApiError, auth, DEFAULT_SETTINGS, playerSettings } from '@/lib/api'
import { refreshSessionResult, SIGNING_UNAVAILABLE } from '@/lib/authRefresh'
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

vi.mock('@/lib/authRefresh', async importOriginal => {
  const actual = await importOriginal<typeof import('@/lib/authRefresh')>()
  return { ...actual, refreshSessionResult: vi.fn() }
})

const ana = { id: 'p-ana', username: 'ana', role: 'player' as const, is_bot: false, created_at: '' }

/** Runs the root route's beforeLoad, as a navigation does. */
async function boot() {
  const beforeLoad = Route.options.beforeLoad as unknown as () => Promise<void>
  await beforeLoad()
}

const transientFailures: [string, unknown][] = [
  ['a network error', new TypeError('Failed to fetch')],
  ['a 502 from the proxy', new ApiError(502, 'Bad Gateway')],
  ['a 500', new ApiError(500, 'internal_error')],
  ['a 429', new ApiError(429, 'rate_limited')],
]

describe('root auth bootstrap', () => {
  let connectGateway: Mock<(url: string) => void>

  beforeEach(() => {
    localStorage.clear()
    connectGateway = vi.fn<(url: string) => void>()
    useSocketStore.setState({ connectGateway })
    useAppStore.setState({ player: null })
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS }, hydratedFor: null })
    vi.mocked(auth.me).mockReset()
    vi.mocked(refreshSessionResult).mockReset()
    vi.mocked(playerSettings.get).mockReturnValue(new Promise(() => {}))
  })

  it('signs the player in when auth-service answers', async () => {
    vi.mocked(auth.me).mockResolvedValue(ana)
    await boot()
    expect(useAppStore.getState().player).toEqual(ana)
    expect(connectGateway).toHaveBeenCalledTimes(1)
    expect(refreshSessionResult).not.toHaveBeenCalled()
  })

  it.each(transientFailures)('retries through the refresh after %s', async (_name, failure) => {
    vi.mocked(auth.me).mockRejectedValueOnce(failure).mockResolvedValue(ana)
    vi.mocked(refreshSessionResult).mockResolvedValue('ok')
    await boot()
    expect(refreshSessionResult).toHaveBeenCalledTimes(1)
    expect(auth.me).toHaveBeenCalledTimes(2)
    expect(useAppStore.getState().player).toEqual(ana)
    expect(connectGateway).toHaveBeenCalledTimes(1)
  })

  it.each(transientFailures)(
    'keeps a signed-in player signed in when auth-service stays unreachable after %s',
    async (_name, failure) => {
      useAppStore.setState({ player: ana })
      vi.mocked(auth.me).mockRejectedValue(failure)
      vi.mocked(refreshSessionResult).mockResolvedValue('unavailable')
      await boot()
      expect(useAppStore.getState().player).toEqual(ana)
      expect(auth.me).toHaveBeenCalledTimes(1)
    },
  )

  it('keeps the player when /auth/me fails again after a refresh that worked', async () => {
    useAppStore.setState({ player: ana })
    vi.mocked(auth.me).mockRejectedValue(new ApiError(503, 'Service Unavailable'))
    vi.mocked(refreshSessionResult).mockResolvedValue('ok')
    await boot()
    expect(useAppStore.getState().player).toEqual(ana)
  })

  it('loads without a player during an outage on a first load, without waiting', async () => {
    vi.mocked(auth.me).mockRejectedValue(new TypeError('Failed to fetch'))
    vi.mocked(refreshSessionResult).mockResolvedValue('unavailable')
    await boot()
    expect(useAppStore.getState().player).toBeNull()
    expect(connectGateway).not.toHaveBeenCalled()
  })

  it('signs the player out when the refresh finds the session gone', async () => {
    useAppStore.setState({ player: ana })
    vi.mocked(auth.me).mockRejectedValue(new ApiError(502, 'Bad Gateway'))
    vi.mocked(refreshSessionResult).mockResolvedValue('failed')
    await boot()
    expect(useAppStore.getState().player).toBeNull()
  })

  it('signs the player out when /auth/me answers 401 after a refresh that worked', async () => {
    useAppStore.setState({ player: ana })
    vi.mocked(auth.me)
      .mockRejectedValueOnce(new ApiError(500, 'internal_error'))
      .mockRejectedValue(new ApiError(401, 'Session expired'))
    vi.mocked(refreshSessionResult).mockResolvedValue('ok')
    await boot()
    expect(useAppStore.getState().player).toBeNull()
  })

  it.each([
    ['401', new ApiError(401, 'Session expired')],
    ['403', new ApiError(403, 'forbidden')],
    ['404', new ApiError(404, 'not_found')],
  ])('signs the player out on %s', async (_name, failure) => {
    useAppStore.setState({ player: ana })
    vi.mocked(auth.me).mockRejectedValue(failure)
    await boot()
    expect(useAppStore.getState().player).toBeNull()
    expect(refreshSessionResult).not.toHaveBeenCalled()
    expect(connectGateway).not.toHaveBeenCalled()
  })

  it('keeps the player through a signing outage the refresh already retries', async () => {
    useAppStore.setState({ player: ana })
    vi.mocked(auth.me).mockRejectedValue(new ApiError(503, SIGNING_UNAVAILABLE))
    await boot()
    expect(useAppStore.getState().player).toEqual(ana)
    expect(refreshSessionResult).not.toHaveBeenCalled()
  })
})
