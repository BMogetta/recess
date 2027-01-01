import { defineAppHotkeys } from '@tanstack/react-hotkeys'
import type { GameShortcuts } from '@/ui/shortcuts'

/**
 * Forged Provenance's rebindable actions. Defaults: R picks a relic and X
 * the forgery to place, Enter or Space places the picked crate, B bids the
 * amount shown and P passes. Reveal targets and the bid amount stay
 * controls, reached with Tab.
 * @package
 */
export const FORGED_PROVENANCE_HOTKEYS = defineAppHotkeys({
  'forgedprovenance.pickRelic': {
    hotkey: 'R',
    scope: 'forgedprovenance',
    meta: { name: 'forgedprovenance.shortcuts.pickRelic' },
  },
  'forgedprovenance.pickForgery': {
    hotkey: 'X',
    scope: 'forgedprovenance',
    meta: { name: 'forgedprovenance.shortcuts.pickForgery' },
  },
  'forgedprovenance.place': {
    hotkey: { default: 'Enter', alternates: ['Space'] },
    scope: 'forgedprovenance',
    meta: { name: 'forgedprovenance.shortcuts.place' },
  },
  'forgedprovenance.bid': {
    hotkey: 'B',
    scope: 'forgedprovenance',
    meta: { name: 'forgedprovenance.shortcuts.bid' },
  },
  'forgedprovenance.pass': {
    hotkey: 'P',
    scope: 'forgedprovenance',
    meta: { name: 'forgedprovenance.shortcuts.pass' },
  },
})

/** Keyboard shortcuts of Forged Provenance. @package */
export const forgedProvenanceShortcuts: GameShortcuts = {
  boardStage: true,
  hand: false,
  hotkeys: FORGED_PROVENANCE_HOTKEYS,
  fixed: [{ keys: [['escape']], action: 'forgedprovenance.shortcuts.closeDialog' }],
}
