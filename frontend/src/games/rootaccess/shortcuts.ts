import { CARD_HAND_NAV_SHORTCUTS } from '@/ui/cards'
import type { GameShortcuts } from '@/ui/shortcuts'

/** Keyboard shortcuts of Root Access, for the shortcuts overlay. @package */
export const rootAccessShortcuts: GameShortcuts = {
  boardStage: false,
  shortcuts: [
    ...CARD_HAND_NAV_SHORTCUTS,
    { keys: [['enter'], ['space']], action: 'rootaccess.shortcuts.select' },
    { keys: [['escape']], action: 'rootaccess.shortcuts.clear' },
  ],
}
