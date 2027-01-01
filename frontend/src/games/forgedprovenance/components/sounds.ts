import { defineGameSounds, type SoundDeriver, type SoundStep } from '@/lib/sfx'
import type { ForgedProvenanceState } from './types'

const EVENTS = [
  'place',
  'bid',
  'pass',
  'reveal',
  'seal',
  'cursed',
  'lose_crate',
  'eliminated',
] as const

type Event = (typeof EVENTS)[number]

/**
 * Every Forged Provenance event that can make a sound, and the sound we
 * chose. The result (who won) is the session's.
 * @package
 */
export const forgedProvenanceSounds = defineGameSounds(EVENTS, {
  start: 'game.start',
  my_turn: 'game.my_turn',
  timer_warning: null,
  win: 'game.win',
  lose: 'game.lose',
  tie: 'game.draw',
  // A crate set down on the auction floor.
  place: 'chip.place',
  // A paddle raised.
  bid: 'chip.handle',
  pass: null,
  // A lid pried open.
  reveal: 'card.draw',
  // The seal pressed into wax.
  seal: 'chip.stack',
  // The Cursed Forgery turns up.
  cursed: 'game.card_play',
  // A crate taken off the floor for good.
  lose_crate: 'card.discard',
  eliminated: 'game.elimination',
})

/** Gap between the last reveal and the seal or the curse. */
const RESULT_DELAY_MS = 350

/**
 * Sounds between two states (anyone's moves). The opening reveal adds a
 * crate per dealer at once and plays one placement.
 * @package
 */
export const forgedProvenanceSoundEvents: SoundDeriver<ForgedProvenanceState, Event> = (
  prev,
  next,
) => {
  if (!prev) return []
  const steps: SoundStep<Event>[] = []
  const last = next.last_appraisal
  const ended = last !== null && last.round !== prev.last_appraisal?.round
  if (ended) {
    steps.push('reveal', { event: last.success ? 'seal' : 'cursed', delayMs: RESULT_DELAY_MS })
  } else if (next.reveals.length > prev.reveals.length) {
    steps.push('reveal')
  }
  if (last?.lost && (ended || !prev.last_appraisal?.lost)) {
    steps.push({
      event: last.eliminated ? 'eliminated' : 'lose_crate',
      delayMs: RESULT_DELAY_MS * 2,
    })
  }
  if (next.bids.length > prev.bids.length && next.round === prev.round) {
    steps.push(next.bids[next.bids.length - 1].amount > 0 ? 'bid' : 'pass')
  }
  const stacked = (s: ForgedProvenanceState) =>
    s.players.reduce((n, p) => n + (s.stack_counts[p] ?? 0), 0)
  if (next.round === prev.round && stacked(next) > stacked(prev)) steps.push('place')
  return steps
}
