import { defineGameSounds, type SoundDeriver, type SoundStep } from '@/lib/sfx'
import type { BureaucracyState } from './types'

const EVENTS = ['deal', 'offer', 'look', 'pass_on', 'reveal', 'take', 'sanction'] as const

type Event = (typeof EVENTS)[number]

/**
 * Every Bureaucracy event that can make a sound, and the sound we chose.
 * The result (who lost) is the session's.
 * @package
 */
export const bureaucracySounds = defineGameSounds(EVENTS, {
  start: 'game.start',
  my_turn: 'game.my_turn',
  timer_warning: null,
  win: 'game.win',
  lose: 'game.lose',
  tie: 'game.draw',
  deal: 'card.deal',
  // A dossier slid face down across the desk.
  offer: 'card.play',
  // A peek under the folder flap.
  look: 'card.draw',
  pass_on: 'card.play',
  // The verdict turns the folder over.
  reveal: 'game.card_play',
  // Filed into a Liability Tray.
  take: 'chip.place',
  sanction: 'game.elimination',
})

/** Gap between the reveal and the card landing in a tray. */
const TAKE_DELAY_MS = 350

/**
 * Sounds between two states (anyone's moves). A first render of a fresh
 * deal is the deal itself.
 * @package
 */
export const bureaucracySoundEvents: SoundDeriver<BureaucracyState, Event> = (prev, next) => {
  if (!prev) return next.rounds_played === 0 && !next.round ? ['deal'] : []
  const steps: SoundStep<Event>[] = []
  if (next.rounds_played > prev.rounds_played) {
    steps.push('reveal', { event: 'take', delayMs: TAKE_DELAY_MS })
    if (next.end_reason === 'sanction') steps.push({ event: 'sanction', delayMs: TAKE_DELAY_MS })
    return steps
  }
  const was = prev.round
  const now = next.round
  if (!now) return steps
  if (!was || was.number !== now.number) steps.push('offer')
  else if (now.chain.length > was.chain.length) steps.push('pass_on')
  else if (now.seen_by.length > was.seen_by.length) steps.push('look')
  return steps
}
