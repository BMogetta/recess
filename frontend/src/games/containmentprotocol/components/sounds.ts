import { defineGameSounds, type SoundDeriver, type SoundStep } from '@/lib/sfx'
import type { ContainmentProtocolState } from './types'

const EVENTS = [
  'deal',
  'clue',
  'play',
  'fault',
  'discard',
  'draw',
  'bonus_clue',
  'final_round',
] as const

type Event = (typeof EVENTS)[number]

/**
 * Every Containment Protocol event that can make a sound, and the sound we
 * chose. The team result (win or lose) is the session's.
 * @package
 */
export const containmentProtocolSounds = defineGameSounds(EVENTS, {
  start: 'game.start',
  my_turn: 'game.my_turn',
  timer_warning: null,
  win: 'game.win',
  lose: 'game.lose',
  tie: 'game.draw',
  deal: 'card.deal',
  // Clue tokens are chips: spending one sets it down.
  clue: 'chip.place',
  // A module installed on its stack.
  play: 'card.play',
  // A wrong module: the misfire hits the table.
  fault: 'chip.collide',
  discard: 'card.discard',
  // The replacement card, after the play or discard lands.
  draw: 'card.draw',
  // A clue token earned back.
  bonus_clue: 'chip.stack',
  final_round: null,
})

/** Gap between a played or discarded card and the replacement draw. */
const DRAW_DELAY_MS = 350

const actionKey = (s: ContainmentProtocolState) =>
  `${s.turn}|${JSON.stringify(s.last_action ?? null)}`

/**
 * Sounds between two states, read from the last action (anyone's). A first
 * render before any action is the opening deal.
 * @package
 */
export const containmentProtocolSoundEvents: SoundDeriver<ContainmentProtocolState, Event> = (
  prev,
  next,
) => {
  const la = next.last_action
  if (!prev) return la ? [] : ['deal']
  const steps: SoundStep<Event>[] = []
  if (la && actionKey(prev) !== actionKey(next)) {
    switch (la.action) {
      case 'clue':
        steps.push('clue')
        break
      case 'play':
        steps.push(la.success ? 'play' : 'fault')
        break
      case 'discard':
        steps.push('discard')
        break
    }
    if (la.bonus_clue) steps.push('bonus_clue')
    if (la.drew) steps.push({ event: 'draw', delayMs: DRAW_DELAY_MS })
  }
  if (next.final_round && !prev.final_round) steps.push('final_round')
  return steps
}
