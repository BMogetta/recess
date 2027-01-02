import type { CableColor, ClueChoice, ContainmentProtocolState, FaceCard, HandCard } from './types'
import { CLUE_COLORS, VALUES } from './types'

/** Card IDs a clue would point at (section 5.1, multicolor rule). @package */
export function touchedBy(hand: HandCard[], clue: ClueChoice): number[] {
  return hand
    .filter(c =>
      'color' in clue ? c.color === clue.color || c.color === 'MULTI' : c.value === clue.value,
    )
    .map(c => c.id)
}

/** Every clue choice for a hand, with the cards it touches. @package */
export function clueOptions(
  hand: HandCard[],
): { choice: ClueChoice; key: string; touched: number[] }[] {
  return [
    ...CLUE_COLORS.map(color => ({ choice: { color } as ClueChoice, key: color })),
    ...VALUES.map(value => ({ choice: { value } as ClueChoice, key: String(value) })),
  ].map(o => ({ ...o, touched: touchedBy(hand, o.choice) }))
}

/** Move payload for a clue. @package */
export function cluePayload(target: string, clue: ClueChoice): Record<string, unknown> {
  return 'color' in clue
    ? { action: 'clue', target, color: clue.color }
    : { action: 'clue', target, value: clue.value }
}

/** Move payload for playing a card onto its stack. @package */
export function playPayload(cardId: number): Record<string, unknown> {
  return { action: 'play', card_id: cardId }
}

/** Move payload for discarding a card. @package */
export function discardPayload(cardId: number): Record<string, unknown> {
  return { action: 'discard', card_id: cardId }
}

/** Teammates in turn order, starting after `self`. @package */
export function turnOrder(players: string[], self: string): string[] {
  const i = players.indexOf(self)
  if (i < 0) return players
  return [...players.slice(i + 1), ...players.slice(0, i)]
}

/** Discard pile grouped by color, values ascending. @package */
export function groupDiscard(
  discard: FaceCard[],
  colors: string[],
): { color: string; values: number[] }[] {
  return colors.map(color => ({
    color,
    values: discard
      .filter(c => c.color === color)
      .map(c => c.value)
      .sort((a, b) => a - b),
  }))
}

/** Points of a Base Mode game: five systems of five. */
const BASE_MAX_SCORE = 25

/**
 * Rating label key for a final team score (section 7). Base Mode (25 points)
 * tops out at legendary. Advanced Mode (six systems, 30 points) has its own
 * table: 25 to 29 is legendary with another verdict, and only the maximum is
 * divine.
 *
 * @package
 */
export function teamRatingKey(score: number, maxScore: number): string {
  const base = 'containmentprotocol.rating.'
  const advanced = maxScore > BASE_MAX_SCORE
  if (advanced && score >= maxScore) return `${base}divine`
  if (advanced && score >= BASE_MAX_SCORE) return `${base}legendaryAdvanced`
  if (score >= maxScore) return `${base}legendary`
  if (score >= 21) return `${base}extraordinary`
  if (score >= 16) return `${base}excellent`
  if (score >= 11) return `${base}honorable`
  if (score >= 6) return `${base}mediocre`
  return `${base}horrible`
}

/** Whether the local player may discard now (section 5.2). @package */
export function canDiscard(state: ContainmentProtocolState): boolean {
  return state.clues < state.max_clues
}

/** Whether a face-up card would extend its system stack now. @package */
export function isPlayable(stacks: Record<string, number>, color: string, value: number): boolean {
  return color !== '' && value > 0 && value === (stacks[color] ?? 0) + 1
}

/**
 * Whether the clues alone prove a hidden card is playable now: every color
 * and value it may still be extends its stack (move hints, own hand).
 *
 * @package
 */
export function knownPlayable(stacks: Record<string, number>, card: HandCard): boolean {
  const { colors, values } = card.knowledge
  if (colors.length === 0 || values.length === 0) return false
  return colors.every(c => values.every(v => isPlayable(stacks, c, v)))
}

/** Short letter shown on a card next to its color, for color-blind players. @package */
export function colorLetter(color: string): string {
  return color === 'MULTI' ? 'M' : color.charAt(0)
}

/** @package */
export function isCableColor(color: string): color is CableColor {
  return ['RED', 'BLUE', 'GREEN', 'YELLOW', 'WHITE', 'MULTI'].includes(color)
}
