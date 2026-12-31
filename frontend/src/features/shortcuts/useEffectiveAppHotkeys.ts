import { type AppHotkeys, type AppHotkeysState, useHotkeysContext } from '@tanstack/react-hotkeys'
import { useCallback, useSyncExternalStore } from 'react'
import { APP_HOTKEYS } from './catalog'

/**
 * The catalog with the player's bindings applied, re-rendering when they
 * change. TanStack's `useAppHotkeys` throws outside a provider; this falls
 * back to the defaults, so a component that only shows keys (the overlay,
 * the top bar button) also renders in isolation, as in unit tests.
 */
export function useEffectiveAppHotkeys(): AppHotkeys {
  const store = useHotkeysContext()?.appHotkeysStore ?? null
  const subscribe = useCallback(
    (onChange: () => void) => (store ? store.store.subscribe(onChange).unsubscribe : () => {}),
    [store],
  )
  const getState = useCallback((): AppHotkeysState | null => store?.store.get() ?? null, [store])
  const state = useSyncExternalStore(subscribe, getState, getState)
  return state?.appHotkeys ?? APP_HOTKEYS
}
