import { CARD_HAND_NAV_SHORTCUTS } from '@/ui/cards'
import type { GameShortcuts } from '@/ui/shortcuts'

/** Keyboard shortcuts of Borderwatch, for the shortcuts overlay. @package */
export const borderwatchShortcuts: GameShortcuts = {
  boardStage: true,
  shortcuts: [
    ...CARD_HAND_NAV_SHORTCUTS,
    { keys: [['enter'], ['space']], action: 'borderwatch.shortcuts.select' },
    { keys: [['escape']], action: 'borderwatch.shortcuts.cancel' },
  ],
}
