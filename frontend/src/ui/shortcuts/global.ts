import { defineAppHotkeys } from '@tanstack/react-hotkeys'
import type { Shortcut } from './types'

/**
 * Actions every page has, in the global scope. Defaults: `?` help, `C`
 * messages, `F` friends, `,` settings, `N` the table notepad (the game
 * screen registers it). Players can rebind each one.
 */
export const GLOBAL_HOTKEYS = defineAppHotkeys({
  'global.help': { hotkey: '?', meta: { name: 'shortcuts.global.help' } },
  'global.chat': { hotkey: 'C', meta: { name: 'shortcuts.global.chat' } },
  'global.friends': { hotkey: 'F', meta: { name: 'shortcuts.global.friends' } },
  'global.settings': { hotkey: ',', meta: { name: 'shortcuts.global.settings' } },
  'global.notepad': { hotkey: 'N', meta: { name: 'shortcuts.global.notepad' } },
})

/**
 * Escape is not rebindable: every dialog, panel and popover closes on it
 * through the shared Escape stack.
 */
export const GLOBAL_FIXED_SHORTCUTS: readonly Shortcut[] = [
  { keys: [['escape']], action: 'shortcuts.general.close' },
]
