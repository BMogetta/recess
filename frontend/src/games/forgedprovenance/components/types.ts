import type { ForgedprovenanceState as GeneratedState } from '@/lib/schema-generated.zod'
import type { AvatarSpec } from '@/ui/avatar'

/**
 * Filtered Forged Provenance state as the server sends it. Generated from
 * shared/schemas/defs/forgedprovenance_state.json.
 *
 * @package
 */
export type ForgedProvenanceState = GeneratedState

/** A crate: an Authentic Relic or the Cursed Forgery. @package */
export type Tile = 'relic' | 'forgery'

/** The two tile kinds, relics first. @package */
export const TILES: readonly Tile[] = ['relic', 'forgery']

/** A tile turned face up in an appraisal. @package */
export type Reveal = ForgedProvenanceState['reveals'][number]

/** How the last appraisal ended. @package */
export type Appraisal = NonNullable<ForgedProvenanceState['last_appraisal']>

/** The six cosmetic dealer identities, by seat. @package */
export const IDENTITIES = [
  'archivist',
  'restorer',
  'broker',
  'smuggler',
  'curator',
  'patron',
] as const

/** @package */
export type Identity = (typeof IDENTITIES)[number]

/** Authentication Seals that win the game. @package */
export const SEALS_TO_WIN = 2

/** Tiles each dealer starts with. @package */
export const TILES_PER_PLAYER = 4

/** @package */
export interface PlayerInfo {
  id: string
  username: string
  is_bot?: boolean
  bot_profile?: 'easy' | 'medium' | 'hard' | 'aggressive'
  /** From the room's player list; null when it carried none. */
  avatar?: AvatarSpec | null
}
