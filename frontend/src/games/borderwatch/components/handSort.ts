import type { HandSortKeys, HandSortMode } from '@/ui/cards'
import { type CardKind, cardKind, FACTIONS, parseTroop } from './types'

const KINDS: readonly CardKind[] = [
  'troop',
  'wild',
  'terrain',
  'scout',
  'redeploy',
  'ambush',
  'defector',
  'unknown',
]

function troopKey(card: string): { faction: number; value: number } | null {
  const t = parseTroop(card)
  return t ? { faction: FACTIONS.indexOf(t.faction), value: t.value } : null
}

/** Orders the Borderwatch hand menu offers. @package */
export const BW_SORT_MODES: readonly HandSortMode[] = ['drawn', 'value', 'suit', 'type', 'manual']

/**
 * Borderwatch hand sorts. Troops first by the chosen key; order cards
 * follow, grouped by kind, so a sorted hand reads troops then orders.
 * @package
 */
export const BW_SORT_KEYS: HandSortKeys<string> = {
  value: card => {
    const t = troopKey(card)
    return t ? [0, t.value, t.faction] : [1, KINDS.indexOf(cardKind(card)), card]
  },
  suit: card => {
    const t = troopKey(card)
    return t ? [0, t.faction, t.value] : [1, KINDS.indexOf(cardKind(card)), card]
  },
  type: card => {
    const t = troopKey(card)
    return [KINDS.indexOf(cardKind(card)), t?.faction ?? 0, t?.value ?? 0, card]
  },
}
