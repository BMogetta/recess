import { defineAppHotkeys } from '@tanstack/react-hotkeys'
import type { GameShortcuts } from '@/ui/shortcuts'

/**
 * Containment Protocol's rebindable actions. Defaults: Enter or Space play
 * the selected card, X discards it. Clues stay buttons, reached with Tab.
 * @package
 */
export const CONTAINMENT_PROTOCOL_HOTKEYS = defineAppHotkeys({
  'containmentprotocol.confirm': {
    hotkey: { default: 'Enter', alternates: ['Space'] },
    scope: 'containmentprotocol',
    meta: { name: 'containmentprotocol.shortcuts.confirm' },
  },
  'containmentprotocol.discard': {
    hotkey: 'X',
    scope: 'containmentprotocol',
    meta: { name: 'containmentprotocol.shortcuts.discard' },
  },
})

/** Keyboard shortcuts of Containment Protocol. @package */
export const containmentProtocolShortcuts: GameShortcuts = {
  boardStage: false,
  hand: true,
  hotkeys: CONTAINMENT_PROTOCOL_HOTKEYS,
  fixed: [],
}
