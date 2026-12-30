import { useTranslation } from 'react-i18next'
import type { AvatarSpec, GameId } from '@/lib/schema-generated.zod'
import { Avatar } from '@/ui/avatar'
import { testId } from '@/utils/testId'
import styles from '../Profile.module.css'

interface ProfileHeaderProps {
  playerId: string
  username?: string
  displayName?: string
  pronouns?: string
  /** Spec from the profile response; the default shows while it loads. */
  avatar?: AvatarSpec
  bio?: string
  country?: string
  favoriteGame?: GameId | null
  /** Achievement key the player chose as their title. */
  title?: string
  isLoading: boolean
  isBot?: boolean
  botProfile?: 'easy' | 'medium' | 'hard' | 'aggressive'
  /** Own profile only: opens the avatar builder. */
  onEditAvatar?: () => void
  /** Own profile only: opens the profile editor. */
  onEditProfile?: () => void
}

export function ProfileHeader({
  playerId,
  username,
  displayName,
  pronouns,
  avatar,
  bio,
  country,
  favoriteGame,
  title,
  isLoading,
  isBot = false,
  botProfile,
  onEditAvatar,
  onEditProfile,
}: ProfileHeaderProps) {
  const { t } = useTranslation()

  if (isLoading) {
    return (
      <div className={styles.headerInfo}>
        <span
          className='pulse'
          style={{ color: 'var(--color-text-muted)', fontSize: 'var(--text-sm)' }}
        >
          {t('profile.loadingProfile')}
        </span>
      </div>
    )
  }

  const name = username ?? playerId.slice(0, 8)
  const shownName = displayName || name

  return (
    <>
      <div className={styles.avatarSlot}>
        <Avatar
          playerId={playerId}
          spec={avatar}
          size='fill'
          className={styles.avatar}
          label={t('avatar.of', { name: shownName })}
          testIdSuffix='profile'
        />
        {onEditAvatar && (
          <button
            type='button'
            className={`btn btn-secondary btn-sm ${styles.editAvatarBtn}`}
            onClick={onEditAvatar}
            {...testId('profile-edit-avatar-btn')}
          >
            {t('avatar.edit')}
          </button>
        )}
      </div>

      <div className={styles.headerInfo}>
        <div className={styles.usernameRow}>
          <h1 className={styles.username} {...testId('profile-username')}>
            {shownName}
          </h1>
          {pronouns && (
            <span className={styles.pronouns} {...testId('profile-pronouns')}>
              {pronouns}
            </span>
          )}
          {isBot && (
            <span className={styles.botBadge} {...testId('profile-bot-badge')}>
              {t('room.bot')}
              {botProfile && (
                <>
                  <span className={styles.botBadgeSep} aria-hidden='true'>
                    ·
                  </span>
                  <span className={styles.botBadgeProfile}>{botProfile}</span>
                </>
              )}
            </span>
          )}
        </div>
        {displayName && displayName !== name && (
          <span className={styles.handle} {...testId('profile-handle')}>
            @{name}
          </span>
        )}
        {title && (
          <span className={styles.playerTitle} {...testId('profile-title')}>
            {t(`achievements.${title}.name`, { defaultValue: title })}
          </span>
        )}
        {bio && <p className={styles.bio}>{bio}</p>}
        <div className={styles.metaRow}>
          {favoriteGame && (
            <span className={styles.favoriteGame} {...testId('profile-favorite-game')}>
              {t('profile.favoriteGame', {
                game: t(`lobby.gameNames.${favoriteGame}`, { defaultValue: favoriteGame }),
              })}
            </span>
          )}
          {country && <span className={styles.country}>{country}</span>}
        </div>
        {onEditProfile && (
          <button
            type='button'
            className={`btn btn-ghost btn-sm ${styles.editProfileBtn}`}
            onClick={onEditProfile}
            {...testId('profile-edit-btn')}
          >
            {t('profile.edit.open')}
          </button>
        )}
      </div>
    </>
  )
}
