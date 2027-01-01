import type { ResolvedSettings } from '@/stores/settingsStore'

const PREFIX = 'tf:settings:'

/**
 * The key before the cache was split per player. Whoever signed in last
 * wrote it, so it is removed rather than read.
 */
const LEGACY_KEY = 'tf:settings'

/** Local storage key of one player's cached settings. */
export function settingsCacheKey(playerId: string): string {
  return `${PREFIX}${playerId}`
}

/**
 * The player's settings as last cached on this device, so a reload shows
 * them before the settings request returns. Null when there are none or
 * local storage is unavailable.
 */
export function loadCachedSettings(playerId: string): ResolvedSettings | null {
  try {
    localStorage.removeItem(LEGACY_KEY)
    const raw = localStorage.getItem(settingsCacheKey(playerId))
    if (!raw) return null
    return JSON.parse(raw) as ResolvedSettings
  } catch {
    return null
  }
}

export function saveCachedSettings(playerId: string, settings: ResolvedSettings): void {
  try {
    localStorage.setItem(settingsCacheKey(playerId), JSON.stringify(settings))
  } catch {
    // Local storage unavailable (private browsing): the server copy remains.
  }
}

/**
 * Removes every cached settings map on this device. Runs on logout, so the
 * next player on a shared device starts from their own settings.
 */
export function clearCachedSettings(): void {
  try {
    const keys: string[] = []
    for (let i = 0; i < localStorage.length; i++) {
      const key = localStorage.key(i)
      if (key === LEGACY_KEY || key?.startsWith(PREFIX)) keys.push(key)
    }
    for (const key of keys) localStorage.removeItem(key)
  } catch {
    // Local storage unavailable: nothing was cached either.
  }
}
