import { useDebouncedCallback } from '@tanstack/react-pacer'
import { useCallback } from 'react'
import { type PlayerSettingMap, playerSettings } from '@/lib/api'
import { type ResolvedSettings, useSettingsStore } from '@/stores/settingsStore'
import { useAppStore } from '@/stores/store'
import { useToast } from '@/ui/Toast'
import { catchToAppError } from '@/utils/errors'

// Same key the app root reads on boot, so a reload shows the latest values
// before the settings request returns.
const SETTINGS_CACHE_KEY = 'tf:settings'

function saveSettingsToCache(settings: ResolvedSettings) {
  try {
    localStorage.setItem(SETTINGS_CACHE_KEY, JSON.stringify(settings))
  } catch {
    // localStorage unavailable: the backend copy still persists the change.
  }
}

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
 * Changes one player setting: optimistic store update, local cache write and
 * a debounced backend sync (600ms after the last change). Each sync sends the
 * full current settings, so rapid changes never write a partial map.
 */
export function usePlayerSettingChange() {
  const playerId = useAppStore(s => s.player?.id)
  const updateSetting = useSettingsStore(s => s.updateSetting)
  const toast = useOptionalToast()

  const syncToBackend = useDebouncedCallback(
    async (next: PlayerSettingMap) => {
      if (!playerId) return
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
      saveSettingsToCache(next)
      syncToBackend(next)
    },
    [updateSetting, syncToBackend],
  )
}
