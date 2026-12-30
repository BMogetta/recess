import { testId } from '@/utils/testId'
import styles from './Avatar.module.css'
import type { AvatarSpec } from './avatarSpec'
import { avatarDataUri } from './renderAvatar'
import { usePlayerAvatar } from './usePlayerAvatar'

/**
 * Preset sizes. `fill` takes the size of the box the caller's className
 * gives it, for layouts that already size their avatar slot.
 */
export type AvatarSize = 'xs' | 'sm' | 'md' | 'lg' | 'xl' | 'fill'

export interface AvatarProps {
  playerId: string
  /**
   * Spec to render instead of the player's saved one (the builder preview).
   * When omitted, the saved spec is fetched and the default shows meanwhile.
   */
  spec?: AvatarSpec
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
  const saved = usePlayerAvatar(playerId, spec === undefined)
  const uri = avatarDataUri(spec ?? saved)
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
