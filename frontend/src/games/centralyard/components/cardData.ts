import { type CardName, GOODS, GUARD, isGood, minSale } from './types'

/**
 * Card art data. Every Central Yard card is a record: its ink drawing, its
 * suit hue, its deck count and its sale rule. The sale rule picks the stamp
 * shape, the paper and how the slip is pinned, so one face component draws
 * any card; a new card is a new record and at most one new ink drawing.
 */

/** Theme suit hue (--color-suit-{suit} in global.css). @package */
export type Suit = 'red' | 'blue' | 'green' | 'teal' | 'amber' | 'grey' | 'purple'

/** @package */
export type InkId = 'phone' | 'pills' | 'shiv' | 'clothes' | 'tea' | 'cigs' | 'guard' | 'fence'

/** @package */
export type PaperKind = 'ruled' | 'graph' | 'hatch'

/** @package */
export type StampKind = 'round' | 'box' | 'oval'

/** @package */
export type SaleRule = 'basic' | 'expensive' | 'favor'

/** @package */
export interface SaleRuleArt {
  stamp: StampKind
  paper: PaperKind
  /** Goods slips are taped up; favors hang from a string tag. */
  mount: 'tape' | 'tag'
}

/** One look per sale rule: stamp, paper and mount all differ. @package */
export const SALE_RULE_ART: Record<SaleRule, SaleRuleArt> = {
  basic: { stamp: 'round', paper: 'ruled', mount: 'tape' },
  expensive: { stamp: 'box', paper: 'graph', mount: 'tape' },
  favor: { stamp: 'oval', paper: 'hatch', mount: 'tag' },
}

/** @package */
export interface CardArt {
  ink: InkId
  suit: Suit
  /** Copies in the 55-card deck (mirrors deckComposition in the engine). */
  copies: number
}

/** Art per card; each card has its own ink drawing. @package */
export const CARD_ART: Record<CardName, CardArt> = {
  GOOD_PHONE: { ink: 'phone', suit: 'blue', copies: 6 },
  GOOD_PILLS: { ink: 'pills', suit: 'green', copies: 6 },
  GOOD_SHIV: { ink: 'shiv', suit: 'red', copies: 6 },
  GOOD_CLOTHES: { ink: 'clothes', suit: 'grey', copies: 8 },
  GOOD_TEA: { ink: 'tea', suit: 'teal', copies: 8 },
  GOOD_CIGS: { ink: 'cigs', suit: 'amber', copies: 10 },
  [GUARD]: { ink: 'guard', suit: 'purple', copies: 11 },
}

/** Every card id of the game. @package */
export const ALL_CARDS: readonly CardName[] = [...GOODS, GUARD]

/** @package */
export function saleRule(card: CardName): SaleRule {
  if (!isGood(card)) return 'favor'
  return minSale(card) > 1 ? 'expensive' : 'basic'
}

/** @package */
export interface CardRecord extends CardArt, SaleRuleArt {
  card: CardName
  rule: SaleRule
  /** Smallest legal sale (1 for favors, which are never sold). */
  minSale: number
}

/** Art record of a card. @package */
export function cardRecord(card: CardName): CardRecord {
  const rule = saleRule(card)
  return {
    card,
    rule,
    minSale: isGood(card) ? minSale(card) : 1,
    ...CARD_ART[card],
    ...SALE_RULE_ART[rule],
  }
}

/** CSS value for a suit hue. @package */
export function suitColor(suit: Suit): string {
  return `var(--color-suit-${suit})`
}
