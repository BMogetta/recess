import type { BureaucracyState as GeneratedState } from '@/lib/schema-generated.zod'
import type { AvatarSpec } from '@/ui/avatar'

/**
 * Filtered Bureaucracy state as the server sends it. Generated from
 * shared/schemas/defs/bureaucracy_state.json.
 *
 * @package
 */
export type BureaucracyState = GeneratedState

/** One dossier card. @package */
export type Dossier = BureaucracyState['trays'][string][number]

/** The eight dossier types, in deck order. @package */
export const DOSSIER_TYPES = [
  'tax_audit',
  'zoning_citation',
  'noise_complaint',
  'health_violation',
  'subpoena',
  'permit_freeze',
  'bribery_probe',
  'asset_seizure',
] as const

/** @package */
export type DossierType = (typeof DOSSIER_TYPES)[number]

/** Copies of each type in the deck. @package */
export const COPIES_PER_TYPE = 8

/** Copies of one type in a Liability Tray that end the game. @package */
export const SANCTION_COUNT = 4

/** @package */
export function isDossierType(value: string): value is DossierType {
  return (DOSSIER_TYPES as readonly string[]).includes(value)
}

/** @package */
export interface PlayerInfo {
  id: string
  username: string
  is_bot?: boolean
  bot_profile?: 'easy' | 'medium' | 'hard' | 'aggressive'
  /** From the room's player list; null when it carried none. */
  avatar?: AvatarSpec | null
}
