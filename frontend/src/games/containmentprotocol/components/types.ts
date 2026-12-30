import type { ContainmentprotocolState } from '@/lib/schema-generated.zod'
import type { AvatarSpec } from '@/ui/avatar'

/**
 * Filtered Containment Protocol state as the server sends it. Generated from
 * shared/schemas/defs/containmentprotocol_state.json.
 *
 * @package
 */
export type ContainmentProtocolState = ContainmentprotocolState

/** @package */
export type CableColor = 'RED' | 'BLUE' | 'GREEN' | 'YELLOW' | 'WHITE' | 'MULTI'

/** Colors a clue may name: multicolor never (strict rule). @package */
export const CLUE_COLORS = ['RED', 'BLUE', 'GREEN', 'YELLOW', 'WHITE'] as const

/** @package */
export const VALUES = [1, 2, 3, 4, 5] as const

/** One card in a hand, with its public clue knowledge. @package */
export type HandCard = ContainmentProtocolState['hands'][string][number]

/** A face-up card (discard pile, last action). @package */
export type FaceCard = ContainmentProtocolState['discard'][number]

/** A clue the local player is composing. @package */
export type ClueChoice = { color: (typeof CLUE_COLORS)[number] } | { value: number }

/** @package */
export interface PlayerInfo {
  id: string
  username: string
  is_bot?: boolean
  bot_profile?: 'easy' | 'medium' | 'hard' | 'aggressive'
  /** From the room's player list; null when it carried none. */
  avatar?: AvatarSpec | null
}
