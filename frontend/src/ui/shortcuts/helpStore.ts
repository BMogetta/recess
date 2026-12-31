import { create } from 'zustand'

interface ShortcutsHelpState {
  /** Whether the shortcuts overlay is open. */
  open: boolean
  setOpen: (open: boolean) => void
  /** The game on screen, whose keys the overlay adds; null outside a game. */
  gameId: string | null
  setGameId: (gameId: string | null) => void
}

/**
 * The shortcuts overlay is one dialog for the whole app: `?` opens it on any
 * page, and the game top bar's keyboard button opens the same one.
 */
export const useShortcutsHelp = create<ShortcutsHelpState>(set => ({
  open: false,
  setOpen: open => set({ open }),
  gameId: null,
  setGameId: gameId => set({ gameId }),
}))
