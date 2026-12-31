import { defineGameSounds } from '@/lib/sfx'

/** Every Root Access event that can make a sound, and the sound we chose. @package */
export const rootAccessSounds = defineGameSounds(
  [
    'deal',
    'draw',
    'play',
    'discard',
    'debugger_pull',
    'shuffle',
    'elimination',
    'token_gain',
    'round_end',
  ],
  {
    start: 'game.start',
    my_turn: 'game.my_turn',
    timer_warning: null,
    win: 'game.win',
    lose: 'game.lose',
    tie: 'game.draw',
    // The first hand of a game (the second card follows as a draw).
    deal: 'card.deal',
    draw: 'card.draw',
    // The local player's own play, sounded as it is sent.
    play: 'card.play',
    // An opponent's card landing on the discard pile.
    discard: 'card.discard',
    // The Debugger hands the player its extra cards to choose from.
    debugger_pull: 'card.pack_pull',
    // A new round: the deck is gathered and shuffled.
    shuffle: 'card.shuffle',
    elimination: 'game.elimination',
    // Only the local player's tokens, so a round end is not a chorus.
    token_gain: 'chip.place',
    round_end: 'game.round_end',
  },
)
