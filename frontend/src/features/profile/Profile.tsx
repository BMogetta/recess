import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { type CSSProperties, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useBlockPlayer } from '@/hooks/useBlockPlayer'
import { players } from '@/lib/api'
import { keys } from '@/lib/queryClient'
import { useAppStore } from '@/stores/store'
import { AvatarBuilder, defaultAvatarSpec } from '@/ui/avatar'
import { testId } from '@/utils/testId'
import { AchievementGrid } from './AchievementGrid'
import { bannerToken } from './banner'
import { MatchHistory } from './components/MatchHistory'
import { ProfileEditor } from './components/ProfileEditor'
import { ProfileHeader } from './components/ProfileHeader'
import styles from './Profile.module.css'
import { useProfileMutations } from './useProfileMutations'

const PAGE_SIZE = 20

export function Profile({ playerId }: { playerId: string }) {
  const navigate = useNavigate()
  const currentPlayer = useAppStore(s => s.player)
  const [page, setPage] = useState(0)
  const [editing, setEditing] = useState<'avatar' | 'profile' | null>(null)
  const { avatar: saveAvatar } = useProfileMutations(playerId)
  // Bumped each time the builder opens, so a save that finishes after the
  // builder was closed and reopened does not close the new one.
  const builderSession = useRef(0)
  const openEditor = (which: 'avatar' | 'profile') => {
    if (which === 'avatar') builderSession.current += 1
    setEditing(which)
  }

  const { data: stats, isLoading: statsLoading } = useQuery({
    queryKey: keys.playerStats(playerId),
    queryFn: () => players.stats(playerId),
    staleTime: 30_000,
  })

  const { data: profile, isLoading: profileLoading } = useQuery({
    queryKey: keys.playerProfile(playerId),
    queryFn: () => players.profile(playerId),
    staleTime: 60_000,
  })

  const { data: matchData, isLoading: matchesLoading } = useQuery({
    queryKey: keys.playerMatches(playerId, page),
    queryFn: () => players.matches(playerId, PAGE_SIZE, page * PAGE_SIZE),
    staleTime: 30_000,
  })

  const { data: achievements, isLoading: achievementsLoading } = useQuery({
    queryKey: keys.playerAchievements(playerId),
    queryFn: () => players.achievements(playerId),
    staleTime: 60_000,
  })

  const { t } = useTranslation()
  const isOwnProfile = currentPlayer?.id === playerId
  const isLoading = statsLoading || profileLoading
  const { block, unblock, isBlocked, blockPending, unblockPending } = useBlockPlayer()
  const blocked = isBlocked(playerId)

  return (
    <div className={`${styles.root} page-enter`}>
      <div className={styles.container}>
        <header
          className={styles.header}
          data-banner={profile?.banner_color ?? undefined}
          style={
            profile?.banner_color
              ? ({ '--profile-banner': bannerToken(profile.banner_color) } as CSSProperties)
              : undefined
          }
        >
          <ProfileHeader
            playerId={playerId}
            username={profile?.username ?? (isOwnProfile ? currentPlayer?.username : undefined)}
            displayName={profile?.display_name}
            pronouns={profile?.pronouns}
            avatar={profile?.avatar}
            bio={profile?.bio}
            country={profile?.country}
            favoriteGame={profile?.favorite_game}
            title={profile?.title}
            isBot={profile?.is_bot}
            botProfile={profile?.bot_profile}
            isLoading={isLoading}
            onEditAvatar={isOwnProfile && profile ? () => openEditor('avatar') : undefined}
            onEditProfile={isOwnProfile && profile ? () => openEditor('profile') : undefined}
          />
          {!isOwnProfile && currentPlayer && (
            <div className={styles.profileActions}>
              {blocked ? (
                <button
                  type='button'
                  className='btn btn-ghost btn-sm'
                  onClick={() => unblock(playerId)}
                  disabled={unblockPending}
                  {...testId('profile-unblock-btn')}
                >
                  {unblockPending ? t('profile.unblocking') : t('profile.unblock')}
                </button>
              ) : (
                <button
                  type='button'
                  className={`btn btn-ghost btn-sm ${styles.blockBtn}`}
                  onClick={() =>
                    block({
                      targetId: playerId,
                      username: playerId.slice(0, 8),
                      avatar: profile?.avatar,
                    })
                  }
                  disabled={blockPending}
                  {...testId('profile-block-btn')}
                >
                  {blockPending ? t('profile.blocking') : t('profile.block')}
                </button>
              )}
            </div>
          )}
        </header>

        {editing === 'avatar' && (
          <AvatarBuilder
            playerId={playerId}
            initial={profile?.avatar ?? defaultAvatarSpec(playerId)}
            saving={saveAvatar.isPending}
            error={saveAvatar.isError ? t('avatar.saveFailed') : null}
            onSave={spec => {
              const session = builderSession.current
              saveAvatar.mutate(spec, {
                onSuccess: () => {
                  if (builderSession.current === session) setEditing(null)
                },
              })
            }}
            onClose={() => {
              saveAvatar.reset()
              setEditing(null)
            }}
          />
        )}
        {editing === 'profile' && profile && (
          <ProfileEditor profile={profile} onClose={() => setEditing(null)} />
        )}

        {stats && (
          <div className={styles.statsBar} {...testId('stats-bar')}>
            <div className={styles.stat}>
              <span className={styles.statLabel}>{t('profile.games')}</span>
              <span className={styles.statValue}>{stats.total_games}</span>
            </div>
            <div className={styles.statDivider} />
            <div className={styles.stat}>
              <span className={styles.statLabel}>{t('profile.wins')}</span>
              <span className={styles.statValue}>{stats.wins}</span>
            </div>
            <div className={styles.statDivider} />
            <div className={styles.stat}>
              <span className={styles.statLabel}>{t('profile.losses')}</span>
              <span className={styles.statValue}>{stats.losses}</span>
            </div>
            <div className={styles.statDivider} />
            <div className={styles.stat}>
              <span className={styles.statLabel}>{t('profile.draws')}</span>
              <span className={styles.statValue}>{stats.draws}</span>
            </div>
            <div className={styles.statDivider} />
            <div className={styles.stat}>
              <span className={styles.statLabel}>{t('profile.winRate')}</span>
              <span className={styles.statValue}>
                {stats.total_games > 0
                  ? `${Math.round((stats.wins / stats.total_games) * 100)}%`
                  : '—'}
              </span>
            </div>
          </div>
        )}

        <div className={styles.sectionTitle}>{t('profile.achievements')}</div>
        <AchievementGrid achievements={achievements ?? []} isLoading={achievementsLoading} />

        <div className={styles.sectionTitle}>{t('profile.matchHistory')}</div>

        <MatchHistory
          matches={matchData?.matches ?? []}
          total={matchData?.total ?? 0}
          page={page}
          pageSize={PAGE_SIZE}
          isLoading={matchesLoading}
          onPageChange={setPage}
          onViewReplay={sessionId =>
            navigate({ to: '/sessions/$sessionId/history', params: { sessionId } })
          }
        />
      </div>
    </div>
  )
}
