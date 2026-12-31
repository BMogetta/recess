import { useAppStore } from '@/stores/store'
import { GLOBAL_HOTKEYS, useActionHotkeys, useShortcutsHelp } from '@/ui/shortcuts'
import { ShortcutsOverlay } from './ShortcutsOverlay'

/**
 * The global actions that live outside any one component (help, messages,
 * friends) and the one shortcuts overlay. Settings registers its own key in
 * the header, where its dialog lives. Messages and friends need a player.
 */
export function GlobalHotkeys() {
  const signedIn = useAppStore(s => s.player !== null)
  const open = useShortcutsHelp(s => s.open)
  const gameId = useShortcutsHelp(s => s.gameId)
  const setOpen = useShortcutsHelp(s => s.setOpen)

  useActionHotkeys([
    {
      hotkey: GLOBAL_HOTKEYS['global.help'],
      run: () => setOpen(!open),
      // `?` closes the help it opened, but never opens it over another dialog.
      ignoreModals: open,
    },
    {
      hotkey: GLOBAL_HOTKEYS['global.chat'],
      run: () => {
        const { dmTarget, setDmTarget } = useAppStore.getState()
        setDmTarget(dmTarget === null ? '__inbox__' : null)
      },
      enabled: signedIn,
    },
    {
      hotkey: GLOBAL_HOTKEYS['global.friends'],
      run: () => {
        const { friendsOpen, setFriendsOpen } = useAppStore.getState()
        setFriendsOpen(!friendsOpen)
      },
      enabled: signedIn,
    },
  ])

  return open ? <ShortcutsOverlay gameId={gameId} onClose={() => setOpen(false)} /> : null
}
