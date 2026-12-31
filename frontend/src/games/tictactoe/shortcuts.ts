import { defineAppHotkeys } from '@tanstack/react-hotkeys'
import type { GameShortcuts } from '@/ui/shortcuts'

// `name` takes the square number from the id (`actionLabel`); `group` names
// the single overlay row that lists all nine.
const square = { name: 'ttt.shortcuts.square', group: 'ttt.shortcuts.squares' }

/**
 * Tic-Tac-Toe's rebindable actions: number keys mark a square, 1 to 9 in
 * reading order (1 top left, 9 bottom right). @package
 */
export const TIC_TAC_TOE_HOTKEYS = defineAppHotkeys({
  'tictactoe.square1': { hotkey: '1', scope: 'tictactoe', meta: square },
  'tictactoe.square2': { hotkey: '2', scope: 'tictactoe', meta: square },
  'tictactoe.square3': { hotkey: '3', scope: 'tictactoe', meta: square },
  'tictactoe.square4': { hotkey: '4', scope: 'tictactoe', meta: square },
  'tictactoe.square5': { hotkey: '5', scope: 'tictactoe', meta: square },
  'tictactoe.square6': { hotkey: '6', scope: 'tictactoe', meta: square },
  'tictactoe.square7': { hotkey: '7', scope: 'tictactoe', meta: square },
  'tictactoe.square8': { hotkey: '8', scope: 'tictactoe', meta: square },
  'tictactoe.square9': { hotkey: '9', scope: 'tictactoe', meta: square },
})

/** Keyboard shortcuts of Tic-Tac-Toe. @package */
export const ticTacToeShortcuts: GameShortcuts = {
  boardStage: false,
  hand: false,
  hotkeys: TIC_TAC_TOE_HOTKEYS,
  fixed: [],
}
