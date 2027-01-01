import { useCallback } from 'react'
import type { PlayerSettingMap } from '@/lib/api'
import {
  type GameSettingKey,
  type GameSettingsGameId,
  resolveGameSetting,
  type StoredGameSettings,
} from '@/lib/gameSettings'
import { useSettingsStore } from '@/stores/settingsStore'
import { usePlayerSettingChange } from './usePlayerSettingChange'

/**
 * One per-game setting for a game renderer: the player's value, or the
 * default while none is stored. Read only, so a game component needs no
 * network or app shell.
 */
export function useGameSettingValue<G extends GameSettingsGameId>(
  gameId: G,
  key: GameSettingKey<G>,
): boolean {
  return useSettingsStore(s =>
    resolveGameSetting(s.settings.game_settings as StoredGameSettings | undefined, gameId, key),
  )
}

/**
 * The value of a per-game setting and a function that saves a new one with
 * the other player settings (optimistic, cached, then synced to the server).
 */
export function useGameSetting<G extends GameSettingsGameId>(
  gameId: G,
  key: GameSettingKey<G>,
): [boolean, (value: boolean) => void] {
  const value = useGameSettingValue(gameId, key)
  const change = usePlayerSettingChange()
  const set = useCallback(
    (next: boolean) => {
      const all = (useSettingsStore.getState().settings.game_settings ?? {}) as StoredGameSettings
      change('game_settings', {
        ...all,
        [gameId]: { ...all[gameId], [key]: next },
      } as PlayerSettingMap['game_settings'])
    },
    [change, gameId, key],
  )
  return [value, set]
}
