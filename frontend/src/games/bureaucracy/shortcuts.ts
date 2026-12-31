import { defineAppHotkeys } from '@tanstack/react-hotkeys'
import { CARD_HAND_NAV_SHORTCUTS } from '@/ui/cards'
import type { GameShortcuts } from '@/ui/shortcuts'

/**
 * Bureaucracy's rebindable actions. Defaults: Enter or Space send the card
 * being passed, T calls the declaration true and B calls it a bluff (false),
 * L looks at the card to pass it on. Recipients and declarations stay
 * buttons, reached with Tab.
 * @package
 */
export const BUREAUCRACY_HOTKEYS = defineAppHotkeys({
  'bureaucracy.send': {
    hotkey: { default: 'Enter', alternates: ['Space'] },
    scope: 'bureaucracy',
    meta: { name: 'bureaucracy.shortcuts.send' },
  },
  'bureaucracy.judgeTrue': {
    hotkey: 'T',
    scope: 'bureaucracy',
    meta: { name: 'bureaucracy.shortcuts.judgeTrue' },
  },
  'bureaucracy.judgeFalse': {
    hotkey: 'B',
    scope: 'bureaucracy',
    meta: { name: 'bureaucracy.shortcuts.judgeFalse' },
  },
  'bureaucracy.look': {
    hotkey: 'L',
    scope: 'bureaucracy',
    meta: { name: 'bureaucracy.shortcuts.look' },
  },
})

/** Keyboard shortcuts of Bureaucracy. @package */
export const bureaucracyShortcuts: GameShortcuts = {
  boardStage: true,
  hand: true,
  hotkeys: BUREAUCRACY_HOTKEYS,
  fixed: [
    ...CARD_HAND_NAV_SHORTCUTS,
    { keys: [['enter'], ['space']], action: 'bureaucracy.shortcuts.select' },
    { keys: [['escape']], action: 'bureaucracy.shortcuts.cancel' },
  ],
}
