import {
  type CardKind,
  cardKind,
  FACTIONS,
  type Faction,
  ORDER_CARDS,
  type OrderCard,
  orderKey,
  parseTroop,
  WILD_CARDS,
} from './types'

/**
 * Card art data. Every Borderwatch card is a record: a troop resolves to its
 * faction's arms, an order to its wax seal mark. The faces render any record
 * with the same primitives (Pennant, Shield, Ribbon, SealedScroll, WaxSeal),
 * so a new card is a new record and at most one new glyph in heraldry.tsx.
 */

/** Theme suit hue (--color-suit-{suit} in global.css). @package */
export type Suit = 'red' | 'blue' | 'green' | 'amber' | 'purple' | 'grey'

/** Field division of a shield: the colour-independent pattern. @package */
export type DivisionId = 'bend' | 'chevron' | 'pale' | 'fess' | 'saltire' | 'quarterly'

/** Charge drawn over the field: the faction's emblem. @package */
export type ChargeId = 'sword' | 'bow' | 'pine' | 'horseshoe' | 'star' | 'hammer'

/** Mark pressed into an order's wax seal ('tower' is the order deck back). @package */
export type SealMarkId =
  | 'tower'
  | 'crown'
  | 'banner'
  | 'buckler'
  | 'snowflake'
  | 'trench'
  | 'eye'
  | 'arrows'
  | 'daggers'
  | 'door'

/** @package */
export interface FactionArms {
  suit: Suit
  division: DivisionId
  charge: ChargeId
}

/**
 * Arms per faction. Division and charge are both unique, so factions differ
 * by two shape cues besides the hue (a unit test checks it).
 * @package
 */
export const FACTION_ARMS: Record<Faction, FactionArms> = {
  CRIMSON: { suit: 'red', division: 'bend', charge: 'sword' },
  SAPPHIRE: { suit: 'blue', division: 'chevron', charge: 'bow' },
  EMERALD: { suit: 'green', division: 'pale', charge: 'pine' },
  AMBER: { suit: 'amber', division: 'fess', charge: 'horseshoe' },
  PURPLE: { suit: 'purple', division: 'saltire', charge: 'star' },
  SLATE: { suit: 'grey', division: 'quarterly', charge: 'hammer' },
}

/** Seal mark per order card, each unique. @package */
export const ORDER_SEALS: Record<OrderCard, SealMarkId> = {
  ORD_CHAMPION: 'crown',
  ORD_VANGUARD: 'banner',
  ORD_SQUIRE: 'buckler',
  ORD_BLIZZARD: 'snowflake',
  ORD_TRENCH: 'trench',
  ORD_SCOUT: 'eye',
  ORD_REDEPLOY: 'arrows',
  ORD_AMBUSH: 'daggers',
  ORD_DEFECTOR: 'door',
}

/** @package */
export interface TroopRecord {
  type: 'troop'
  card: string
  faction: Faction
  /** i18n key suffix of the faction (crimson). */
  key: string
  value: number
  arms: FactionArms
}

/** @package */
export interface OrderRecord {
  type: 'order'
  card: OrderCard
  /** i18n key suffix of the order (ambush). */
  key: string
  kind: CardKind
  /** Wild orders join a formation with a value: they carry a pennant. */
  wild: boolean
  mark: SealMarkId
}

/** @package */
export type CardRecord = TroopRecord | OrderRecord

/** Art record of a card id, or null for an id the client does not know. @package */
export function cardRecord(card: string): CardRecord | null {
  const troop = parseTroop(card)
  if (troop) {
    return {
      type: 'troop',
      card,
      faction: troop.faction,
      key: troop.faction.toLowerCase(),
      value: troop.value,
      arms: FACTION_ARMS[troop.faction],
    }
  }
  if ((ORDER_CARDS as readonly string[]).includes(card)) {
    const order = card as OrderCard
    return {
      type: 'order',
      card: order,
      key: orderKey(order),
      kind: cardKind(order),
      wild: WILD_CARDS.includes(order),
      mark: ORDER_SEALS[order],
    }
  }
  return null
}

/** Every card id of the game, troops by faction then orders. @package */
export const ALL_CARDS: readonly string[] = [
  ...FACTIONS.flatMap(f => Array.from({ length: 9 }, (_, i) => `${f}_${i + 1}`)),
  ...ORDER_CARDS,
]

/** CSS value for a suit hue. @package */
export function suitColor(suit: Suit): string {
  return `var(--color-suit-${suit})`
}
