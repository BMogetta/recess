import { defineGameSounds, type SoundDeriver, type SoundStep } from '@/lib/sfx'
import type { CentralYardState } from './types'

const EVENTS = [
  'deal',
  'take_good',
  'take_guards',
  'exchange',
  'sell',
  'bonus',
  'market_refill',
  'round_end',
  'seal',
] as const

type Event = (typeof EVENTS)[number]

/** Every Central Yard event that can make a sound, and the sound we chose. @package */
export const centralYardSounds = defineGameSounds(EVENTS, {
  start: 'game.start',
  my_turn: 'game.my_turn',
  timer_warning: null,
  win: 'game.win',
  lose: 'game.lose',
  tie: 'game.draw',
  // Hands and market dealt for a round.
  deal: 'card.deal',
  take_good: 'card.draw',
  take_guards: 'card.draw',
  exchange: 'card.play',
  // Goods Tokens counted out for the sale.
  sell: 'chip.handle',
  // A Bonus Token on top of a big sale.
  bonus: 'chip.stack',
  // The market refills right after a take; one sound for the move is enough.
  market_refill: null,
  round_end: 'game.round_end',
  // A Seal of Excellence: the round's prize lands.
  seal: 'chip.collide',
})

const actionKey = (s: CentralYardState) =>
  `${s.round}|${s.round_turns}|${JSON.stringify(s.last_action ?? null)}`

const sealCount = (s: CentralYardState) =>
  Object.values(s.seals ?? {}).reduce((sum, n) => sum + n, 0)

/** Pause between a round's result and the next deal, at normal speed. */
const NEXT_DEAL_DELAY_MS = 600

/**
 * Sounds between two states: the move in the last action (anyone's), then a
 * finished round, its seal and the next deal. A first render on a fresh round
 * is the deal.
 * @package
 */
export const centralYardSoundEvents: SoundDeriver<CentralYardState, Event> = (prev, next) => {
  if (!prev) return next.round === 1 && next.round_turns === 0 ? ['deal'] : []
  const steps: SoundStep<Event>[] = []
  const la = next.last_action
  if (la && actionKey(prev) !== actionKey(next)) {
    switch (la.action) {
      case 'take_good':
        steps.push('take_good')
        break
      case 'take_guards':
        steps.push('take_guards')
        break
      case 'exchange':
        steps.push('exchange')
        break
      case 'sell':
        steps.push('sell')
        if (la.bonus_tier) steps.push('bonus')
        break
    }
    if (la.refilled && la.refilled.length > 0) steps.push('market_refill')
  }
  // The last round of a match ends without a new one, so the summary (not
  // the round number) marks a finished round.
  if ((next.last_round?.round ?? 0) > (prev.last_round?.round ?? 0)) steps.push('round_end')
  if (sealCount(next) > sealCount(prev)) steps.push('seal')
  if (next.round > prev.round) steps.push({ event: 'deal', delayMs: NEXT_DEAL_DELAY_MS })
  return steps
}
