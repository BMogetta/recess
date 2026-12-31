import { defineAppHotkeys } from '@tanstack/react-hotkeys'
import { CARD_HAND_NAV_SHORTCUTS } from '@/ui/cards'
import type { GameShortcuts } from '@/ui/shortcuts'

/** Root Access's rebindable actions. Default: Enter or Space play. @package */
export const ROOT_ACCESS_HOTKEYS = defineAppHotkeys({
  'rootaccess.confirm': {
    hotkey: { default: 'Enter', alternates: ['Space'] },
    scope: 'rootaccess',
    meta: { name: 'rootaccess.shortcuts.confirm' },
  },
})

/** Keyboard shortcuts of Root Access. @package */
export const rootAccessShortcuts: GameShortcuts = {
  boardStage: false,
  hand: true,
  hotkeys: ROOT_ACCESS_HOTKEYS,
  fixed: [
    ...CARD_HAND_NAV_SHORTCUTS,
    { keys: [['enter'], ['space']], action: 'rootaccess.shortcuts.select' },
    { keys: [['escape']], action: 'rootaccess.shortcuts.clear' },
  ],
}
