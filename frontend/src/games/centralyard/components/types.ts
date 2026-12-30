import type { CentralyardState } from '@/lib/schema-generated.zod'

/**
 * Filtered Central Yard state as the server sends it. Generated from
 * shared/schemas/defs/centralyard_state.json.
 *
 * @package
 */
export type CentralYardState = CentralyardState

/** @package */
export const GOODS = [
  'GOOD_PHONE',
  'GOOD_PILLS',
  'GOOD_SHIV',
  'GOOD_CLOTHES',
  'GOOD_TEA',
  'GOOD_CIGS',
] as const

/** @package */
export type GoodName = (typeof GOODS)[number]

/** @package */
export const GUARD = 'UTIL_GUARD'

/** @package */
export type CardName = GoodName | typeof GUARD

/** @package */
export const BONUS_TIERS = ['BON_3', 'BON_4', 'BON_5'] as const

/** @package */
export type BonusTier = (typeof BONUS_TIERS)[number]

/** @package */
export const HAND_LIMIT = 7

/** @package */
export const MARKET_SIZE = 5

/** @package */
export const YARD_CONTROL_POINTS = 5

const EXPENSIVE: ReadonlySet<string> = new Set(['GOOD_PHONE', 'GOOD_PILLS', 'GOOD_SHIV'])

/** @package */
export function isGood(card: string): card is GoodName {
  return (GOODS as readonly string[]).includes(card)
}

/** Smallest legal sale for a goods type (section 5.4). @package */
export function minSale(good: GoodName): number {
  return EXPENSIVE.has(good) ? 2 : 1
}

/** Bonus tier earned by selling `count` cards, or null. @package */
export function tierForSale(count: number): BonusTier | null {
  if (count === 3) return 'BON_3'
  if (count === 4) return 'BON_4'
  if (count >= 5) return 'BON_5'
  return null
}

/** i18n key suffix for a card name, e.g. GOOD_TEA -> tea. @package */
export function cardKey(card: string): string {
  return card === GUARD ? 'guard' : card.replace('GOOD_', '').toLowerCase()
}
