import { defineAppHotkeys } from '@tanstack/react-hotkeys'
import { CARD_HAND_NAV_SHORTCUTS } from '@/ui/cards'
import type { GameShortcuts } from '@/ui/shortcuts'

/**
 * Borderwatch's rebindable actions. Defaults: Enter or Space confirm, K
 * claims, P passes, D and O draw from the troop and order decks. @package
 */
export const BORDERWATCH_HOTKEYS = defineAppHotkeys({
  'borderwatch.confirm': {
    hotkey: { default: 'Enter', alternates: ['Space'] },
    scope: 'borderwatch',
    meta: { name: 'borderwatch.shortcuts.confirm' },
  },
  'borderwatch.claim': {
    hotkey: 'K',
    scope: 'borderwatch',
    meta: { name: 'borderwatch.shortcuts.claim' },
  },
  'borderwatch.pass': {
    hotkey: 'P',
    scope: 'borderwatch',
    meta: { name: 'borderwatch.shortcuts.pass' },
  },
  'borderwatch.drawTroop': {
    hotkey: 'D',
    scope: 'borderwatch',
    meta: { name: 'borderwatch.shortcuts.drawTroop' },
  },
  'borderwatch.drawOrder': {
    hotkey: 'O',
    scope: 'borderwatch',
    meta: { name: 'borderwatch.shortcuts.drawOrder' },
  },
})

/** Keyboard shortcuts of Borderwatch. @package */
export const borderwatchShortcuts: GameShortcuts = {
  boardStage: true,
  hand: true,
  hotkeys: BORDERWATCH_HOTKEYS,
  fixed: [
    ...CARD_HAND_NAV_SHORTCUTS,
    { keys: [['enter'], ['space']], action: 'borderwatch.shortcuts.select' },
    { keys: [['escape']], action: 'borderwatch.shortcuts.cancel' },
  ],
}
