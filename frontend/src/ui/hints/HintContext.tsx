import { createContext, type ReactNode, useContext } from 'react'
import { useSettingsStore } from '@/stores/settingsStore'

// Whether the current session may show hints at all. Ranked sessions turn
// them off whatever the player's setting says, so a hint never helps in a
// rated game. Outside a session (dev previews, galleries) hints are allowed.
const HintsAllowedContext = createContext(true)

/** Lets a session turn move hints off for everything rendered inside it. */
export function HintsAllowed({ allowed, children }: { allowed: boolean; children: ReactNode }) {
  return <HintsAllowedContext.Provider value={allowed}>{children}</HintsAllowedContext.Provider>
}

/**
 * Whether move hints show: the player turned them on in settings and the
 * session allows them (never in ranked).
 */
export function useHintsEnabled(): boolean {
  const setting = useSettingsStore(s => s.settings.show_move_hints)
  const allowed = useContext(HintsAllowedContext)
  return setting && allowed
}
