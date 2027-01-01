import { testId } from '@/utils/testId'
import styles from './Avatar.module.css'
import type { AvatarSpec } from './avatarSpec'
import { useAvatarUri } from './useAvatarUri'
import { usePlayerAvatar } from './usePlayerAvatar'

/**
 * Preset sizes. `fill` takes the size of the box the caller's className
 * gives it, for layouts that already size their avatar slot.
 */
export type AvatarSize = 'xs' | 'sm' | 'md' | 'lg' | 'xl' | 'fill'

export interface AvatarProps {
  playerId: string
  /**
   * The spec to render, with no request:
   * - an `AvatarSpec`: the one a list item carries (or the builder preview);
   * - `null`: the list item carries none (user-service was unavailable), so
   *   the default generated from the player id shows.
   * When omitted (`undefined`), no list provides one: the saved spec is
   * fetched from the player's profile and the default shows meanwhile.
   * Player lists always pass `item.avatar ?? null`.
   */
  spec?: AvatarSpec | null
  size?: AvatarSize
  /**
   * Accessible name. Leave it out when a visible name sits next to the
   * avatar: the image is then decorative.
   */
  label?: string
  className?: string
  testIdSuffix?: string
}

/**
 * The `spec` prop for a player who may be in a list (a game roster, a room's
 * players): the avatar the list carries, `null` when the player is listed
 * without one, `undefined` when the player is not listed (then fetched).
 */
export function avatarFromList(
  entry: { avatar?: AvatarSpec | null } | undefined,
): AvatarSpec | null | undefined {
  return entry ? (entry.avatar ?? null) : undefined
}

/**
 * A player's avatar, rendered client-side as SVG from their avatar spec.
 * Every player has one: without a saved spec it shows the default generated
 * from the player id.
 */
export function Avatar({
  playerId,
  spec,
  size = 'md',
  label,
  className,
  testIdSuffix,
}: AvatarProps) {
  // usePlayerAvatar returns the default without fetching when disabled.
  const saved = usePlayerAvatar(playerId, spec === undefined)
  // Undefined until the renderer chunk loads: the empty circle shows.
  const uri = useAvatarUri(spec ?? saved)
  return (
    <img
      src={uri}
      alt={label ?? ''}
      className={`${styles.avatar} ${styles[size]} ${className ?? ''}`}
      draggable={false}
      {...testId(`avatar-${testIdSuffix ?? playerId}`)}
    />
  )
}
