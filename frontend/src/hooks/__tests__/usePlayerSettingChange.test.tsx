import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DEFAULT_SETTINGS, playerSettings } from '@/lib/api'
import { settingsCacheKey } from '@/lib/settingsCache'
import { useSettingsStore } from '@/stores/settingsStore'
import { useAppStore } from '@/stores/store'
import { usePlayerSettingChange } from '../usePlayerSettingChange'

vi.mock('@/lib/api', async importOriginal => {
  const actual = await importOriginal<typeof import('@/lib/api')>()
  return {
    ...actual,
    playerSettings: {
      ...actual.playerSettings,
      update: vi.fn().mockResolvedValue({ player_id: 'p-bo', settings: {}, updated_at: '' }),
    },
  }
})

/** Changes one setting, then unmounts, which flushes the debounced sync. */
async function changeSetting() {
  const { result, unmount } = renderHook(() => usePlayerSettingChange())
  act(() => result.current('show_move_hints', false))
  await act(async () => unmount())
}

describe('usePlayerSettingChange', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.mocked(playerSettings.update).mockClear()
    useAppStore.setState({
      player: { id: 'p-bo', username: 'bo', role: 'player', is_bot: false, created_at: '' },
    })
  })

  afterEach(() =>
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS }, hydratedFor: null }),
  )

  it('syncs once the player own settings are loaded', async () => {
    useSettingsStore.getState().hydrateSettings({
      player_id: 'p-bo',
      settings: { language: 'en' },
      updated_at: '',
    })
    await changeSetting()
    expect(playerSettings.update).toHaveBeenCalledWith(
      'p-bo',
      expect.objectContaining({ show_move_hints: false, language: 'en' }),
    )
  })

  it('does not sync before the player own settings are loaded', async () => {
    useSettingsStore.getState().setSettings({ ...DEFAULT_SETTINGS })
    await changeSetting()
    expect(playerSettings.update).not.toHaveBeenCalled()
    expect(useSettingsStore.getState().settings.show_move_hints).toBe(false)
  })

  it('never writes settings loaded for another player to this account', async () => {
    useSettingsStore.getState().hydrateSettings({
      player_id: 'p-ana',
      settings: { language: 'es' },
      updated_at: '',
    })
    await changeSetting()
    expect(playerSettings.update).not.toHaveBeenCalled()
  })

  it('caches the change under the player id', async () => {
    useSettingsStore.getState().setSettings({ ...DEFAULT_SETTINGS })
    await changeSetting()
    expect(JSON.parse(localStorage.getItem(settingsCacheKey('p-bo')) ?? '{}')).toMatchObject({
      show_move_hints: false,
    })
    expect(localStorage.getItem('tf:settings')).toBeNull()
  })
})
