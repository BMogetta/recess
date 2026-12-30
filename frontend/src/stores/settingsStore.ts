import { create } from 'zustand'
import type { PlayerSettingMap, PlayerSettings } from '@/lib/api'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { i18n } from '@/lib/i18n'
import { applyPreferences } from '@/lib/preferences'

/** All keys guaranteed non-optional after merging stored values over defaults. */
export type ResolvedSettings = Required<PlayerSettingMap>

interface SettingsState {
  settings: ResolvedSettings

  /** Merge raw API response over defaults. */
  hydrateSettings: (raw: PlayerSettings) => void

  /** Optimistic single-key update. Caller debounces the backend sync. */
  updateSetting: <K extends keyof PlayerSettingMap>(key: K, value: PlayerSettingMap[K]) => void

  /** Replace all settings at once (localStorage cache load). */
  setSettings: (settings: ResolvedSettings) => void
}

/** Applies everything that lives outside the store: tokens and language. */
function applyAll(settings: ResolvedSettings, prevLanguage?: string) {
  applyPreferences(settings)
  if (settings.language && settings.language !== prevLanguage) {
    i18n.changeLanguage(settings.language)
  }
}

export const useSettingsStore = create<SettingsState>((set, get) => ({
  settings: { ...DEFAULT_SETTINGS },

  hydrateSettings: (raw: PlayerSettings) => {
    const merged: ResolvedSettings = { ...DEFAULT_SETTINGS, ...raw.settings }
    set({ settings: merged })
    applyAll(merged)
  },

  updateSetting: (key, value) => {
    const prev = get().settings
    const next = { ...prev, [key]: value }
    set({ settings: next })
    applyAll(next, prev.language)
  },

  // Cached settings may predate newer keys: merge them over the defaults.
  setSettings: settings => {
    const merged: ResolvedSettings = { ...DEFAULT_SETTINGS, ...settings }
    set({ settings: merged })
    applyAll(merged)
  },
}))
