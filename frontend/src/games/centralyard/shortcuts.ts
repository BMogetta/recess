import { CARD_HAND_NAV_SHORTCUTS } from '@/ui/cards'
import type { GameShortcuts } from '@/ui/shortcuts'

/** Keyboard shortcuts of Central Yard, for the shortcuts overlay. @package */
export const centralYardShortcuts: GameShortcuts = {
  boardStage: false,
  shortcuts: [
    ...CARD_HAND_NAV_SHORTCUTS,
    { keys: [['enter'], ['space']], action: 'centralyard.shortcuts.select' },
    { keys: [['escape']], action: 'centralyard.shortcuts.clear' },
  ],
}
