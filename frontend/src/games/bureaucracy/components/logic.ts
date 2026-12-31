import {
  type BureaucracyState,
  COPIES_PER_TYPE,
  DOSSIER_TYPES,
  type Dossier,
  type DossierType,
  isDossierType,
  SANCTION_COUNT,
} from './types'

/** The round in progress, when there is one. @package */
export type Round = NonNullable<BureaucracyState['round']>

/** How the last round ended. @package */
export type Resolution = NonNullable<BureaucracyState['last_round']>

/** Cards per type in a list of cards. @package */
export function countByType(cards: readonly Dossier[]): Record<DossierType, number> {
  const out = Object.fromEntries(DOSSIER_TYPES.map(t => [t, 0])) as Record<DossierType, number>
  for (const c of cards) out[c.type]++
  return out
}

/** The other players in seat order, starting after `self` (all, for a spectator). @package */
export function opponentsOf(players: readonly string[], self: string): string[] {
  const at = players.indexOf(self)
  if (at < 0) return [...players]
  return [...players.slice(at + 1), ...players.slice(0, at)]
}

/**
 * Players the card in play can still go to: still in the game and not
 * involved in the round, in seat order after `from`.
 * @package
 */
export function uninvolved(state: BureaucracyState, from: string): string[] {
  const round = state.round
  if (!round) return []
  return opponentsOf(state.players, from).filter(p => !round.involved.includes(p))
}

/**
 * Copies of `type` the viewer cannot place: not in its own hand, any tray
 * or the card in play it can see. Zero means a declaration of `type` is
 * surely false.
 * @package
 */
export function unplacedCopies(state: BureaucracyState, viewer: string, type: DossierType): number {
  let n = COPIES_PER_TYPE
  for (const c of state.hands[viewer] ?? []) if (c.type === type) n--
  for (const tray of Object.values(state.trays)) for (const c of tray) if (c.type === type) n--
  if (state.round?.card?.type === type) n--
  return Math.max(n, 0)
}

/** True when taking one more `type` would sanction `player`. @package */
export function oneAway(state: BureaucracyState, player: string, type: DossierType): boolean {
  return countByType(state.trays[player] ?? [])[type] >= SANCTION_COUNT - 1
}

/** The declared type of the round, when it is a known type. @package */
export function declaredType(round: Round | null | undefined): DossierType | null {
  return round && isDossierType(round.declared) ? round.declared : null
}

/** Payload of an offer that starts a round. @package */
export function offerPayload(cardId: number, to: string, declared: DossierType) {
  return { action: 'offer', card_id: cardId, to, declared }
}

/** Payload of a pass-on after a look. @package */
export function passOnPayload(to: string, declared: DossierType) {
  return { action: 'pass_on', to, declared }
}

/** Payload of a verdict on the declaration: true says it is true. @package */
export function judgePayload(verdict: boolean) {
  return { action: 'judge', verdict: verdict ? 'true' : 'false' }
}

/** @package */
export const LOOK_PAYLOAD = { action: 'look' }
