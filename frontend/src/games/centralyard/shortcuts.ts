import { defineAppHotkeys } from '@tanstack/react-hotkeys'
import { CARD_HAND_NAV_SHORTCUTS } from '@/ui/cards'
import type { GameShortcuts } from '@/ui/shortcuts'

/**
 * Central Yard's rebindable actions. Defaults: Enter or Space make the
 * selected play, G takes the guards. @package
 */
export const CENTRAL_YARD_HOTKEYS = defineAppHotkeys({
  'centralyard.confirm': {
    hotkey: { default: 'Enter', alternates: ['Space'] },
    scope: 'centralyard',
    meta: { name: 'centralyard.shortcuts.confirm' },
  },
  'centralyard.guards': {
    hotkey: 'G',
    scope: 'centralyard',
    meta: { name: 'centralyard.shortcuts.guards' },
  },
})

/** Keyboard shortcuts of Central Yard. @package */
export const centralYardShortcuts: GameShortcuts = {
  boardStage: false,
  hand: true,
  hotkeys: CENTRAL_YARD_HOTKEYS,
  fixed: [
    ...CARD_HAND_NAV_SHORTCUTS,
    { keys: [['enter'], ['space']], action: 'centralyard.shortcuts.select' },
    { keys: [['escape']], action: 'centralyard.shortcuts.clear' },
  ],
}
