import { type CustomHotkeys, HotkeysProvider } from '@tanstack/react-hotkeys'
import { type ReactNode, useCallback } from 'react'
import { usePlayerSettingChange } from '@/hooks/usePlayerSettingChange'
import { useSettingsStore } from '@/stores/settingsStore'
import { APP_HOTKEYS } from './catalog'

/**
 * The app's root hotkeys provider: the action catalog plus the player's
 * custom bindings from the player settings (`hotkeys`), so a rebinding
 * follows the account to every device. Each change saves the complete
 * snapshot of differences from the defaults, which is what TanStack hands
 * over, so a reset is saved too. `single_key_shortcuts` off suspends every
 * single character shortcut (the keyboard settings switch writes it).
 */
export function HotkeysRoot({ children }: { children: ReactNode }) {
  const custom = useSettingsStore(s => s.settings.hotkeys)
  const singleKeys = useSettingsStore(s => s.settings.single_key_shortcuts)
  const change = usePlayerSettingChange()
  // TanStack drops ids it does not know; keep those saved by a newer
  // client (or for a game this build lacks) instead of deleting them.
  const onCustomHotkeysChange = useCallback(
    (next: CustomHotkeys) => {
      const saved = useSettingsStore.getState().settings.hotkeys
      const unknown = Object.fromEntries(
        Object.entries(saved).filter(([id]) => !(id in APP_HOTKEYS)),
      )
      change('hotkeys', { ...unknown, ...(next as Record<string, string | null>) })
    },
    [change],
  )

  return (
    <HotkeysProvider
      appHotkeys={APP_HOTKEYS}
      customHotkeys={custom as CustomHotkeys}
      onCustomHotkeysChange={onCustomHotkeysChange}
      suspendCharacterKeys={!singleKeys}
    >
      {children}
    </HotkeysProvider>
  )
}
