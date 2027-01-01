import { beforeEach, describe, expect, it, vi } from 'vitest'
import { auth, DEFAULT_SETTINGS, type PlayerSettings, playerSettings } from '@/lib/api'
import { saveCachedSettings } from '@/lib/settingsCache'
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

const player = (id: string) => ({
  id,
  username: id,
  role: 'player' as const,
  is_bot: false,
  created_at: '',
})

/** Runs the root route's beforeLoad, as a navigation does. */
async function boot() {
  const beforeLoad = Route.options.beforeLoad as unknown as () => Promise<void>
  await beforeLoad()
}

describe('root settings load', () => {
  let answer: (raw: PlayerSettings) => void = () => {}

  beforeEach(() => {
    localStorage.clear()
    useSocketStore.setState({ connectGateway: vi.fn() })
    useAppStore.setState({ player: null })
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS }, hydratedFor: null })
    vi.mocked(playerSettings.get).mockImplementation(
      () =>
        new Promise(r => {
          answer = r
        }),
    )
  })

  it('never shows the previous player cached settings to the next one', async () => {
    saveCachedSettings('p-ana', { ...DEFAULT_SETTINGS, show_move_hints: false })
    useSettingsStore.getState().hydrateSettings({
      player_id: 'p-ana',
      settings: { show_move_hints: false },
      updated_at: '',
    })

    vi.mocked(auth.me).mockResolvedValue(player('p-bo'))
    await boot()

    expect(useSettingsStore.getState().settings.show_move_hints).toBe(true)
    expect(useSettingsStore.getState().hydratedFor).toBeNull()
  })

  it('shows the player own cached settings until the server answers', async () => {
    saveCachedSettings('p-bo', { ...DEFAULT_SETTINGS, show_move_hints: false })
    vi.mocked(auth.me).mockResolvedValue(player('p-bo'))
    await boot()
    expect(useSettingsStore.getState().settings.show_move_hints).toBe(false)
    expect(useSettingsStore.getState().hydratedFor).toBeNull()

    answer({ player_id: 'p-bo', settings: { show_move_hints: true }, updated_at: '' })
    await vi.waitFor(() => expect(useSettingsStore.getState().hydratedFor).toBe('p-bo'))
    expect(useSettingsStore.getState().settings.show_move_hints).toBe(true)
  })

  it('drops a settings answer for a player who is no longer signed in', async () => {
    vi.mocked(auth.me).mockResolvedValue(player('p-ana'))
    await boot()
    useAppStore.setState({ player: player('p-bo') })

    answer({ player_id: 'p-ana', settings: { show_move_hints: false }, updated_at: '' })
    await Promise.resolve()
    await Promise.resolve()
    expect(useSettingsStore.getState().hydratedFor).toBeNull()
    expect(useSettingsStore.getState().settings.show_move_hints).toBe(true)
  })
})
