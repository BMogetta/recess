import { defineGameSounds, type SoundDeriver, type SoundStep } from '@/lib/sfx'
import { type BorderwatchState, isOrder } from './types'

const EVENTS = [
  'deal',
  'play',
  'play_order',
  'discard',
  'draw',
  'scout_draw',
  'scout_return',
  'claim',
  'pass',
] as const

type Event = (typeof EVENTS)[number]

/** Every Borderwatch event that can make a sound, and the sound we chose. @package */
export const borderwatchSounds = defineGameSounds(EVENTS, {
  start: 'game.start',
  my_turn: 'game.my_turn',
  timer_warning: null,
  win: 'game.win',
  lose: 'game.lose',
  tie: 'game.draw',
  // Both opening hands, on a fresh board.
  deal: 'card.deal',
  play: 'card.play',
  play_order: 'card.play',
  // Redeploy sending a card off the board.
  discard: 'card.discard',
  draw: 'card.draw',
  // Scout Report takes several cards off the decks at once.
  scout_draw: 'card.pack_pull',
  scout_return: 'card.draw',
  // Securing a post sets a marker on it.
  claim: 'chip.place',
  pass: null,
})

const actionKey = (s: BorderwatchState) =>
  `${s.turn}|${s.seq ?? ''}|${JSON.stringify(s.last_action ?? null)}`

/**
 * Sounds between two states, read from the last action, so opponents' moves
 * sound too. A first render with no action yet is the opening deal.
 * @package
 */
export const borderwatchSoundEvents: SoundDeriver<BorderwatchState, Event> = (prev, next) => {
  const la = next.last_action
  if (!prev) return la ? [] : ['deal']
  if (!la || actionKey(prev) === actionKey(next)) return []
  const steps: SoundStep<Event>[] = []
  switch (la.action) {
    case 'claim':
      steps.push('claim')
      break
    case 'play':
      steps.push(la.card && isOrder(la.card) ? 'play_order' : 'play')
      if (la.to_post === -1) steps.push('discard')
      break
    case 'pass':
      steps.push('pass')
      break
    case 'draw':
      steps.push('draw')
      break
    case 'scout_draw':
      steps.push('scout_draw')
      break
    case 'scout_return':
      steps.push('scout_return')
      break
  }
  return steps
}
