// Move payloads, in the shape the engine parses.

import type { CardName } from './CardDisplay'

/**
 * Plays a card from the hand. `target` and `guess` are sent only for the
 * cards that take them.
 *
 * @package
 */
export function playCardPayload(
  card: CardName,
  target: string | null,
  guess: CardName | null,
): Record<string, unknown> {
  const payload: Record<string, unknown> = { card }
  if (target) payload.target_player_id = target
  if (guess) payload.guess = guess
  return payload
}

/**
 * Resolves a Debugger: the card kept, and the cards put back in order.
 *
 * @package
 */
export function debuggerResolvePayload(
  keep: CardName,
  returnCards: CardName[],
): Record<string, unknown> {
  return { card: 'debugger_resolve', keep, return: returnCards }
}
