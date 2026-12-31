import type { ForgedProvenanceState, Tile } from './types'

/** Live players (seated, not eliminated), in seat order. @package */
export function livePlayers(s: ForgedProvenanceState): string[] {
  return s.players.filter(p => !s.eliminated.includes(p))
}

/** The other players in seat order, starting after `self` (all, for a spectator). @package */
export function othersOf(players: readonly string[], self: string): string[] {
  const at = players.indexOf(self)
  if (at < 0) return [...players]
  return [...players.slice(at + 1), ...players.slice(0, at)]
}

/**
 * Tiles on the table: every face-down crate plus those revealed this
 * round. The most a bid may name.
 * @package
 */
export function tableTotal(s: ForgedProvenanceState): number {
  return s.players.reduce((n, p) => n + (s.stack_counts[p] ?? 0), s.reveals.length)
}

/** The lowest bid the current player may make now. @package */
export function minBid(s: ForgedProvenanceState): number {
  return s.phase === 'bidding' ? s.bid + 1 : 1
}

/** How many of each tile a hand holds. @package */
export function countTiles(tiles: readonly Tile[]): Record<Tile, number> {
  const out: Record<Tile, number> = { relic: 0, forgery: 0 }
  for (const t of tiles) out[t]++
  return out
}

/** Tiles revealed from owner's stack in the appraisal under way. @package */
export function revealedOf(s: ForgedProvenanceState, owner: string): Tile[] {
  return s.reveals.filter(r => r.owner === owner).map(r => r.tile)
}

/**
 * Rival stacks the appraiser may open next: live players other than the
 * appraiser with face-down crates, in seat order after the appraiser.
 * @package
 */
export function revealTargets(s: ForgedProvenanceState): string[] {
  if (s.phase !== 'appraisal') return []
  return othersOf(livePlayers(s), s.appraiser).filter(p => (s.stack_counts[p] ?? 0) > 0)
}

/** Crates the appraiser still has to reveal to reach the bid. @package */
export function revealsLeft(s: ForgedProvenanceState): number {
  return Math.max(0, s.bid - s.reveals.length)
}

/** Highest bid in this round's auction by player, 0 when they only passed. @package */
export function bidOf(s: ForgedProvenanceState, player: string): number {
  return s.bids.reduce((top, b) => (b.player === player ? Math.max(top, b.amount) : top), 0)
}

/** @package */
export function placePayload(tile: Tile): Record<string, unknown> {
  return { action: 'place', tile }
}

/** @package */
export function addPayload(tile: Tile): Record<string, unknown> {
  return { action: 'add', tile }
}

/** @package */
export function bidPayload(amount: number): Record<string, unknown> {
  return { action: 'bid', amount }
}

/** @package */
export const PASS_PAYLOAD: Readonly<Record<string, unknown>> = { action: 'pass' }

/** @package */
export function revealPayload(owner: string): Record<string, unknown> {
  return { action: 'reveal', owner }
}

/** @package */
export function discardPayload(tile: Tile): Record<string, unknown> {
  return { action: 'discard', tile }
}

/** @package */
export function chooseStarterPayload(player: string): Record<string, unknown> {
  return { action: 'choose_starter', player }
}

/** The tile a committed opening move placed, from the phase's own_move. @package */
export function committedTile(ownMove: unknown): Tile | null {
  if (!ownMove || typeof ownMove !== 'object') return null
  const tile = (ownMove as { tile?: unknown }).tile
  return tile === 'relic' || tile === 'forgery' ? tile : null
}

/** Clamps a bid into the legal range. @package */
export function clampBid(s: ForgedProvenanceState, amount: number): number {
  const lo = minBid(s)
  const hi = tableTotal(s)
  if (!Number.isFinite(amount)) return lo
  return Math.min(hi, Math.max(lo, Math.round(amount)))
}
