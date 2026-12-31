import { defineAppHotkeys } from '@tanstack/react-hotkeys'
import { HAND_SCOPE, type Shortcut, useActionHotkeys, useHotkeyScope } from '@/ui/shortcuts'

/**
 * Moving between cards in a `CardHand`, the part of its keyboard handling
 * that is the same in every game. Not rebindable: these keys work on the
 * focused card, like any roving focus group. What Enter, Space and Escape
 * do on a focused card depends on how the game wires the hand, so each game
 * lists those itself.
 */
export const CARD_HAND_NAV_SHORTCUTS: readonly Shortcut[] = [
  { keys: [['left'], ['right']], action: 'shortcuts.hand.move' },
  { keys: [['home'], ['end']], action: 'shortcuts.hand.ends' },
  {
    keys: [
      ['alt', 'left'],
      ['alt', 'right'],
    ],
    action: 'shortcuts.hand.reorder',
  },
]

// `name` takes the card number from the id (`actionLabel`); `group` names
// the single overlay row that lists all nine.
const card = { name: 'shortcuts.hand.card', group: 'shortcuts.hand.cards' }

/**
 * Number keys pick the card at that position in the local hand, as a click
 * would: select it, or play it when it is already selected and the game
 * plays on a second press. Shared by every game with a hand.
 */
export const HAND_HOTKEYS = defineAppHotkeys({
  'hand.card1': { hotkey: '1', scope: HAND_SCOPE, meta: card },
  'hand.card2': { hotkey: '2', scope: HAND_SCOPE, meta: card },
  'hand.card3': { hotkey: '3', scope: HAND_SCOPE, meta: card },
  'hand.card4': { hotkey: '4', scope: HAND_SCOPE, meta: card },
  'hand.card5': { hotkey: '5', scope: HAND_SCOPE, meta: card },
  'hand.card6': { hotkey: '6', scope: HAND_SCOPE, meta: card },
  'hand.card7': { hotkey: '7', scope: HAND_SCOPE, meta: card },
  'hand.card8': { hotkey: '8', scope: HAND_SCOPE, meta: card },
  'hand.card9': { hotkey: '9', scope: HAND_SCOPE, meta: card },
})

const HAND_KEYS = Object.values(HAND_HOTKEYS)

/**
 * Registers the hand keys for a hand of `count` cards: key N calls
 * `onPick(N - 1)` when that card exists and `canPick` allows it.
 */
export function useHandHotkeys(
  count: number,
  onPick: (index: number) => void,
  canPick: (index: number) => boolean,
) {
  useHotkeyScope(HAND_SCOPE)
  useActionHotkeys(
    HAND_KEYS.map((hotkey, index) => ({
      hotkey,
      run: () => onPick(index),
      enabled: index < count && canPick(index),
    })),
  )
}
