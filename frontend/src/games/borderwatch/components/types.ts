import type { BorderwatchState as GeneratedState } from '@/lib/schema-generated.zod'

/**
 * Filtered Borderwatch state as the server sends it. Generated from
 * shared/schemas/defs/borderwatch_state.json.
 *
 * @package
 */
export type BorderwatchState = GeneratedState

/** @package */
export type Post = BorderwatchState['posts'][number]

/** @package */
export type Side = Post['sides'][string]

/** @package */
export type FormationTier = Side['formation']['tier']

/** @package */
export type LastAction = NonNullable<BorderwatchState['last_action']>

/** @package */
export type DeckName = 'troop' | 'order'

/** @package */
export const FACTIONS = ['CRIMSON', 'SAPPHIRE', 'EMERALD', 'AMBER', 'PURPLE', 'SLATE'] as const

/** @package */
export type Faction = (typeof FACTIONS)[number]

/** @package */
export const ORDER_CARDS = [
  'ORD_CHAMPION',
  'ORD_VANGUARD',
  'ORD_SQUIRE',
  'ORD_BLIZZARD',
  'ORD_TRENCH',
  'ORD_SCOUT',
  'ORD_REDEPLOY',
  'ORD_AMBUSH',
  'ORD_DEFECTOR',
] as const

/** @package */
export type OrderCard = (typeof ORDER_CARDS)[number]

/** @package */
export const WILD_CARDS: readonly string[] = ['ORD_CHAMPION', 'ORD_VANGUARD', 'ORD_SQUIRE']

/** @package */
export const TERRAIN_CARDS: readonly string[] = ['ORD_BLIZZARD', 'ORD_TRENCH']

/** @package */
export const POST_COUNT = 9

/** Posts that win by majority (any 5; 3 adjacent also win). @package */
export const MAJORITY_POSTS = 5

/** Formation tiers strongest first, as the engine names them. @package */
export const TIERS = ['color_run', 'same_value', 'color', 'run', 'sum'] as const

/** What playing a card does, which decides its targeting flow. @package */
export type CardKind =
  'troop' | 'wild' | 'terrain' | 'scout' | 'redeploy' | 'ambush' | 'defector' | 'unknown'

/** @package */
export function isOrder(card: string): boolean {
  return card.startsWith('ORD_')
}

/** @package */
export function isTroop(card: string): boolean {
  return parseTroop(card) !== null
}

/** Faction and value of a troop id like CRIMSON_5, or null. @package */
export function parseTroop(card: string): { faction: Faction; value: number } | null {
  const m = /^([A-Z]+)_([1-9])$/.exec(card)
  if (!m || !(FACTIONS as readonly string[]).includes(m[1])) return null
  return { faction: m[1] as Faction, value: Number(m[2]) }
}

/** @package */
export function cardKind(card: string): CardKind {
  if (isTroop(card)) return 'troop'
  if (WILD_CARDS.includes(card)) return 'wild'
  if (TERRAIN_CARDS.includes(card)) return 'terrain'
  switch (card) {
    case 'ORD_SCOUT':
      return 'scout'
    case 'ORD_REDEPLOY':
      return 'redeploy'
    case 'ORD_AMBUSH':
      return 'ambush'
    case 'ORD_DEFECTOR':
      return 'defector'
  }
  return 'unknown'
}

/** Deck a card belongs to (Scout Report returns cards to their own deck). @package */
export function deckOf(card: string): DeckName {
  return isOrder(card) ? 'order' : 'troop'
}

/** i18n key suffix for an order card, e.g. ORD_SCOUT -> scout. @package */
export function orderKey(card: string): string {
  return card.replace('ORD_', '').toLowerCase()
}

/** i18n key suffix for a faction, e.g. CRIMSON -> crimson. @package */
export function factionKey(faction: Faction): string {
  return faction.toLowerCase()
}
