import type { HandSortKeys, HandSortMode } from '@/ui/cards'
import type { Dossier } from './types'

/**
 * Orders the Bureaucracy hand menu offers. The server keeps a hand filed by
 * type (the deal order is never shown), so `drawn` already groups the
 * dossiers by type and the menu names it so; manual keeps the player's own
 * order. Dossiers have no value to sort by.
 * @package
 */
export const BU_SORT_MODES: readonly HandSortMode[] = ['drawn', 'manual']

/** No sorted orders beyond the filed one. @package */
export const BU_SORT_KEYS: HandSortKeys<Dossier> = {}
