import type { Shortcut } from '@/ui/shortcuts'

/**
 * Moving between cards in a `CardHand`, the part of its keyboard handling
 * that is the same in every game. What Enter, Space and Escape do depends on
 * how the game wires the hand, so each game lists those itself.
 */
export const CARD_HAND_NAV_SHORTCUTS: readonly Shortcut[] = [
  { keys: [['left'], ['right']], action: 'shortcuts.hand.move' },
  { keys: [['home'], ['end']], action: 'shortcuts.hand.ends' },
]
