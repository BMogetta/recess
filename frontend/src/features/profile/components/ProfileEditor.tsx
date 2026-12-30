import { useQuery } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useFocusTrap } from '@/hooks/useFocusTrap'
import { ApiError, players } from '@/lib/api'
import { keys } from '@/lib/queryClient'
import {
  type BannerColor,
  type GameId,
  gameIdSchema,
  type PlayerProfile,
} from '@/lib/schema-generated.zod'
import { ModalOverlay } from '@/ui/ModalOverlay'
import { testId } from '@/utils/testId'
import { BANNER_COLORS, bannerToken } from '../banner'
import { useProfileMutations } from '../useProfileMutations'
import styles from './ProfileEditor.module.css'

/** Same limits as upsert_profile.request.json; the server enforces them. */
export const PROFILE_LIMITS = { displayName: 32, pronouns: 24, bio: 160 } as const

interface Props {
  profile: PlayerProfile
  onClose: () => void
}

/** Dialog to edit the public profile fields of the signed-in player. */
export function ProfileEditor({ profile, onClose }: Props) {
  const { t } = useTranslation()
  const trapRef = useFocusTrap<HTMLDivElement>()
  const uid = useId()
  const { profile: save } = useProfileMutations(profile.player_id)

  const [displayName, setDisplayName] = useState(profile.display_name ?? '')
  const [pronouns, setPronouns] = useState(profile.pronouns ?? '')
  const [bio, setBio] = useState(profile.bio ?? '')
  const [favoriteGame, setFavoriteGame] = useState<GameId | ''>(profile.favorite_game ?? '')
  const [title, setTitle] = useState(profile.title ?? '')
  const [banner, setBanner] = useState<BannerColor | ''>(profile.banner_color ?? '')

  // Only unlocked achievements (tier 1 or more) can be a title; the server
  // rejects anything else.
  const { data: achievements } = useQuery({
    queryKey: keys.playerAchievements(profile.player_id),
    queryFn: () => players.achievements(profile.player_id),
    staleTime: 60_000,
  })
  const unlocked = (achievements ?? []).filter(a => a.tier >= 1).map(a => a.achievement_key)
  // Keep the saved title selectable while achievements load (or fail), so the
  // select never looks like it dropped it.
  if (profile.title && !unlocked.includes(profile.title)) unlocked.unshift(profile.title)

  function submit(e: FormEvent) {
    e.preventDefault()
    save.mutate(
      {
        display_name: displayName.trim(),
        pronouns: pronouns.trim(),
        bio: bio.trim(),
        // Not editable here yet; send it back so a save does not clear it,
        // unless it predates validation and would make the save fail.
        country: /^[A-Z]{2}$/.test(profile.country ?? '') ? profile.country : '',
        ...(favoriteGame ? { favorite_game: favoriteGame } : {}),
        ...(title ? { title } : {}),
        ...(banner ? { banner_color: banner } : {}),
      },
      { onSuccess: onClose },
    )
  }

  const error =
    save.error instanceof ApiError && save.error.status === 422
      ? t('profile.edit.titleLocked')
      : save.error
        ? t('profile.edit.saveFailed')
        : null

  const id = (name: string) => `${uid}-${name}`
  return (
    <ModalOverlay onClose={onClose}>
      <div
        ref={trapRef}
        className={styles.modal}
        role='dialog'
        aria-modal='true'
        aria-labelledby={id('title')}
        {...testId('profile-editor')}
      >
        <header className={styles.header}>
          <h2 className={styles.heading} id={id('title')}>
            {t('profile.edit.title')}
          </h2>
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            onClick={onClose}
            aria-label={t('common.close')}
          >
            ✕
          </button>
        </header>

        <form className={styles.form} onSubmit={submit}>
          <div className={styles.field}>
            <label htmlFor={id('display-name')}>{t('profile.edit.displayName')}</label>
            <input
              id={id('display-name')}
              className='input'
              value={displayName}
              maxLength={PROFILE_LIMITS.displayName}
              placeholder={profile.username}
              onChange={e => setDisplayName(e.target.value)}
              {...testId('profile-edit-display-name')}
            />
          </div>

          <div className={styles.field}>
            <label htmlFor={id('pronouns')}>{t('profile.edit.pronouns')}</label>
            <input
              id={id('pronouns')}
              className='input'
              value={pronouns}
              maxLength={PROFILE_LIMITS.pronouns}
              onChange={e => setPronouns(e.target.value)}
              {...testId('profile-edit-pronouns')}
            />
          </div>

          <div className={styles.field}>
            <label htmlFor={id('bio')}>{t('profile.edit.bio')}</label>
            <textarea
              id={id('bio')}
              className={`input ${styles.textarea}`}
              value={bio}
              maxLength={PROFILE_LIMITS.bio}
              rows={3}
              aria-describedby={id('bio-count')}
              onChange={e => setBio(e.target.value)}
              {...testId('profile-edit-bio')}
            />
            <span className={styles.counter} id={id('bio-count')}>
              {t('profile.edit.charsLeft', { count: PROFILE_LIMITS.bio - bio.length })}
            </span>
          </div>

          <div className={styles.field}>
            <label htmlFor={id('game')}>{t('profile.edit.favoriteGame')}</label>
            <select
              id={id('game')}
              className='input'
              value={favoriteGame}
              onChange={e => setFavoriteGame(e.target.value as GameId | '')}
              {...testId('profile-edit-favorite-game')}
            >
              <option value=''>{t('profile.edit.noneOption')}</option>
              {gameIdSchema.options.map(g => (
                <option key={g} value={g}>
                  {t(`lobby.gameNames.${g}`, { defaultValue: g })}
                </option>
              ))}
            </select>
          </div>

          <div className={styles.field}>
            <label htmlFor={id('player-title')}>{t('profile.edit.playerTitle')}</label>
            <select
              id={id('player-title')}
              className='input'
              value={title}
              onChange={e => setTitle(e.target.value)}
              aria-describedby={id('title-hint')}
              {...testId('profile-edit-title')}
            >
              <option value=''>{t('profile.edit.noneOption')}</option>
              {unlocked.map(key => (
                <option key={key} value={key}>
                  {t(`achievements.${key}.name`, { defaultValue: key })}
                </option>
              ))}
            </select>
            <span className={styles.hint} id={id('title-hint')}>
              {t('profile.edit.titleHint')}
            </span>
          </div>

          <fieldset className={styles.field}>
            <legend>{t('profile.edit.banner')}</legend>
            <div className={styles.swatches}>
              <label className={styles.swatchLabel}>
                <input
                  type='radio'
                  name={id('banner')}
                  checked={banner === ''}
                  onChange={() => setBanner('')}
                  className={styles.swatchInput}
                  aria-label={t('profile.edit.noneOption')}
                  {...testId('profile-edit-banner-none')}
                />
                <span className={`${styles.swatch} ${styles.swatchNone}`} aria-hidden='true' />
              </label>
              {BANNER_COLORS.map(color => (
                <label key={color} className={styles.swatchLabel}>
                  <input
                    type='radio'
                    name={id('banner')}
                    checked={banner === color}
                    onChange={() => setBanner(color)}
                    className={styles.swatchInput}
                    aria-label={t(`profile.edit.bannerColors.${color}`)}
                    {...testId(`profile-edit-banner-${color}`)}
                  />
                  <span
                    className={styles.swatch}
                    style={{ background: bannerToken(color) }}
                    aria-hidden='true'
                  />
                </label>
              ))}
            </div>
          </fieldset>

          <footer className={styles.footer}>
            {error && (
              <p className={styles.error} role='alert'>
                {error}
              </p>
            )}
            <button type='button' className='btn btn-ghost' onClick={onClose}>
              {t('common.cancel')}
            </button>
            <button
              type='submit'
              className='btn btn-primary'
              disabled={save.isPending}
              {...testId('profile-edit-save')}
            >
              {save.isPending ? t('avatar.saving') : t('common.save')}
            </button>
          </footer>
        </form>
      </div>
    </ModalOverlay>
  )
}
