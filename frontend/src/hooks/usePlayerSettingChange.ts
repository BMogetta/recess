import { useDebouncedCallback } from '@tanstack/react-pacer'
import { useCallback } from 'react'
import { type PlayerSettingMap, playerSettings } from '@/lib/api'
import { saveCachedSettings } from '@/lib/settingsCache'
import { useSettingsStore } from '@/stores/settingsStore'
import { useAppStore } from '@/stores/store'
import { useToast } from '@/ui/Toast'
import { catchToAppError } from '@/utils/errors'

/**
 * The toast API, or null outside a ToastProvider: in-game controls save
 * settings too, and game components render without the app shell in tests.
 * `useToast` reads its context before it throws, so the hook order holds.
 */
function useOptionalToast(): ReturnType<typeof useToast> | null {
  try {
    // biome-ignore lint/correctness/useHookAtTopLevel: always called once; only its throw is caught
    return useToast()
  } catch {
    return null
  }
}

/**
 * Changes one player setting: optimistic store update, write to the player's
 * local cache and a debounced backend sync (600ms after the last change).
 * Each sync sends the full current settings, so rapid changes never write a
 * partial map. Nothing is sent until the player's own settings have been
 * loaded from the server: before that the store may hold only the defaults,
 * and sending them would overwrite the stored map.
 */
export function usePlayerSettingChange() {
  const playerId = useAppStore(s => s.player?.id)
  const updateSetting = useSettingsStore(s => s.updateSetting)
  const toast = useOptionalToast()

  const syncToBackend = useDebouncedCallback(
    async (next: PlayerSettingMap) => {
      if (!playerId || useSettingsStore.getState().hydratedFor !== playerId) return
      const [err] = await playerSettings
        .update(playerId, next)
        .then(r => [null, r] as const)
        .catch(e => [catchToAppError(e), null] as const)
      if (err) toast?.showError(err)
    },
    // Flush on unmount: a picker or chat that closes within the wait must
    // still save, or the next boot would restore the old value.
    { wait: 600, onUnmount: d => d.flush() },
  )

  return useCallback(
    <K extends keyof PlayerSettingMap>(key: K, value: PlayerSettingMap[K]) => {
      updateSetting(key, value)
      const next = useSettingsStore.getState().settings
      if (playerId) saveCachedSettings(playerId, next)
      syncToBackend(next)
    },
    [playerId, updateSetting, syncToBackend],
  )
}
