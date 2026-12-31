import { defineGameSounds, type SoundDeriver } from '@/lib/sfx'
import type { TicTacToeState } from './TicTacToe'

/** Every Tic-Tac-Toe event that can make a sound, and the sound we chose. @package */
export const ticTacToeSounds = defineGameSounds(['place', 'line'], {
  start: 'game.start',
  my_turn: 'game.my_turn',
  timer_warning: null,
  win: 'game.win',
  lose: 'game.lose',
  tie: 'game.draw',
  // A mark goes down like a token on the table.
  place: 'chip.place',
  // Three in a row; the result sound follows from the game page.
  line: null,
})

type Event = 'place' | 'line'

const filled = (board: readonly string[]) => board.filter(c => c !== '').length

/** Sounds between two board states: a new mark, and a completed line. @package */
export const ticTacToeSoundEvents: SoundDeriver<TicTacToeState, Event> = (prev, next) => {
  if (!prev) return []
  const steps: Event[] = []
  if (filled(next.board) > filled(prev.board)) steps.push('place')
  if (hasLine(next.board) && !hasLine(prev.board)) steps.push('line')
  return steps
}

const LINES = [
  [0, 1, 2],
  [3, 4, 5],
  [6, 7, 8],
  [0, 3, 6],
  [1, 4, 7],
  [2, 5, 8],
  [0, 4, 8],
  [2, 4, 6],
] as const

function hasLine(board: readonly string[]): boolean {
  return LINES.some(([a, b, c]) => !!board[a] && board[a] === board[b] && board[a] === board[c])
}
