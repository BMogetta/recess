import {
  type BorderwatchState,
  type CardKind,
  cardKind,
  type DeckName,
  isOrder,
  isTroop,
  type Post,
  type Side,
} from './types'

// Advisory move checks for the UI. The server is authoritative: these only
// decide which cards, posts and buttons are offered, from the filtered state
// the client already has.

const EMPTY_SIDE: Side = {
  cards: [],
  filled_at: 0,
  complete: false,
  formation: { tier: '', sum: 0 },
}

/** A card on one side of a post. @package */
export interface BoardCard {
  post: number
  card: string
}

/**
 * Why a hand card cannot be played right now (an i18n key suffix under
 * borderwatch.blocked), or null when it can.
 *
 * @package
 */
export type BlockReason = 'orderLimit' | 'championLimit' | 'noSlot' | 'noTarget' | null

/** @package */
export function opponentOf(state: BorderwatchState, playerId: string): string {
  return state.players.find(p => p !== playerId) ?? state.players[0]
}

/** @package */
export function sideOf(post: Post, playerId: string): Side {
  return post.sides[playerId] ?? EMPTY_SIDE
}

/** @package */
export function isContested(post: Post): boolean {
  return post.owner === ''
}

/** True when the player can still add a card to their side of this post. @package */
export function hasOpenSlot(post: Post, playerId: string): boolean {
  return isContested(post) && sideOf(post, playerId).cards.length < post.capacity
}

/** Order-card limits: the global play limit and the one-Champion rule. @package */
export function orderBlock(state: BorderwatchState, playerId: string, card: string): BlockReason {
  if (!isOrder(card)) return null
  const mine = state.orders_played[playerId] ?? 0
  const theirs = state.orders_played[opponentOf(state, playerId)] ?? 0
  if (mine > theirs) return 'orderLimit'
  if (card === 'ORD_CHAMPION' && state.champion_played[playerId]) return 'championLimit'
  return null
}

/** Posts where a troop or wild card may go. @package */
export function placementPosts(state: BorderwatchState, playerId: string): number[] {
  return state.posts.flatMap((p, i) => (hasOpenSlot(p, playerId) ? [i] : []))
}

/** Posts a Blizzard or Trench may be put on. @package */
export function terrainPosts(state: BorderwatchState): number[] {
  return state.posts.flatMap((p, i) => (isContested(p) ? [i] : []))
}

/** The player's own cards on contested posts (Redeploy sources). @package */
export function redeployTargets(state: BorderwatchState, playerId: string): BoardCard[] {
  return state.posts.flatMap((p, post) =>
    isContested(p) ? sideOf(p, playerId).cards.map(card => ({ post, card })) : [],
  )
}

/** Contested posts other than `fromPost` with an open slot on the player's side. @package */
export function moveDestinations(
  state: BorderwatchState,
  playerId: string,
  fromPost: number,
): number[] {
  return placementPosts(state, playerId).filter(i => i !== fromPost)
}

/** Opponent cards on contested posts (Ambush targets). @package */
export function ambushTargets(state: BorderwatchState, playerId: string): BoardCard[] {
  const opp = opponentOf(state, playerId)
  return state.posts.flatMap((p, post) =>
    isContested(p) ? sideOf(p, opp).cards.map(card => ({ post, card })) : [],
  )
}

/**
 * Opponent troop cards (never wild Order cards) on contested posts that have
 * somewhere to go: a different contested post with an open slot on the
 * player's side.
 *
 * @package
 */
export function defectorTargets(state: BorderwatchState, playerId: string): BoardCard[] {
  return ambushTargets(state, playerId).filter(
    t => isTroop(t.card) && moveDestinations(state, playerId, t.post).length > 0,
  )
}

/** Board cards a targeted Order card may pick, by kind. @package */
export function targetsFor(state: BorderwatchState, playerId: string, kind: CardKind): BoardCard[] {
  switch (kind) {
    case 'redeploy':
      return redeployTargets(state, playerId)
    case 'ambush':
      return ambushTargets(state, playerId)
    case 'defector':
      return defectorTargets(state, playerId)
    default:
      return []
  }
}

/** Why `card` cannot be played from hand now, or null when it can. @package */
export function playBlock(state: BorderwatchState, playerId: string, card: string): BlockReason {
  const limit = orderBlock(state, playerId, card)
  if (limit) return limit
  const kind = cardKind(card)
  switch (kind) {
    case 'troop':
    case 'wild':
      return placementPosts(state, playerId).length > 0 ? null : 'noSlot'
    case 'terrain':
      return terrainPosts(state).length > 0 ? null : 'noTarget'
    case 'scout':
      return null
    case 'redeploy':
    case 'ambush':
    case 'defector':
      return targetsFor(state, playerId, kind).length > 0 ? null : 'noTarget'
    default:
      return 'noTarget'
  }
}

/** True when some card in the player's hand has a legal play. @package */
export function hasLegalPlay(state: BorderwatchState, playerId: string): boolean {
  return (state.hands[playerId] ?? []).some(c => playBlock(state, playerId, c) === null)
}

/**
 * Whether the player may claim this post now: only in the claim phase at the
 * start of their turn, and only when the server marks it claimable by them.
 *
 * @package
 */
export function canClaim(state: BorderwatchState, playerId: string, post: number): boolean {
  const p = state.posts[post]
  return state.phase === 'claim' && p !== undefined && isContested(p) && p.claimable_by === playerId
}

/** Cards a Scout Report return must put back. @package */
export function scoutReturnCount(state: BorderwatchState, playerId: string): number {
  return Math.min(2, (state.hands[playerId] ?? []).length)
}

/** Decks a draw may come from (only decks that still have cards). @package */
export function drawableDecks(state: BorderwatchState): DeckName[] {
  const decks: DeckName[] = []
  if (state.troop_count > 0) decks.push('troop')
  if (state.mode === 'orders' && state.order_count > 0) decks.push('order')
  return decks
}

// ---------------------------------------------------------------------------
// Move payloads, in the shape the engine parses.
// ---------------------------------------------------------------------------

/** @package */
export function claimPayload(post: number): Record<string, unknown> {
  return { action: 'claim', post }
}

/** Troop, wild or terrain card onto a post. @package */
export function placePayload(card: string, post: number): Record<string, unknown> {
  return { action: 'play', card, post }
}

/** @package */
export function scoutPayload(): Record<string, unknown> {
  return { action: 'play', card: 'ORD_SCOUT' }
}

/** @package */
export function ambushPayload(post: number, target: string): Record<string, unknown> {
  return { action: 'play', card: 'ORD_AMBUSH', post, target }
}

/** `toPost` -1 discards the card. @package */
export function redeployPayload(
  post: number,
  target: string,
  toPost: number,
): Record<string, unknown> {
  return { action: 'play', card: 'ORD_REDEPLOY', post, target, to_post: toPost }
}

/** @package */
export function defectorPayload(
  post: number,
  target: string,
  toPost: number,
): Record<string, unknown> {
  return { action: 'play', card: 'ORD_DEFECTOR', post, target, to_post: toPost }
}

/** @package */
export function passPayload(): Record<string, unknown> {
  return { action: 'pass' }
}

/** @package */
export function drawPayload(deck: DeckName, scout: boolean): Record<string, unknown> {
  return { action: scout ? 'scout_draw' : 'draw', deck }
}

/** `cards[0]` ends on top of its deck. @package */
export function scoutReturnPayload(cards: string[]): Record<string, unknown> {
  return { action: 'scout_return', cards }
}
