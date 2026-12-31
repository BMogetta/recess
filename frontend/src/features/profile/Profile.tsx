import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { type CSSProperties, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useBlockPlayer } from '@/hooks/useBlockPlayer'
import { players } from '@/lib/api'
import { keys } from '@/lib/queryClient'
import { useAppStore } from '@/stores/store'
import { AvatarBuilder, defaultAvatarSpec } from '@/ui/avatar'
import { ConfirmDialog } from '@/ui/confirm'
import { testId } from '@/utils/testId'
import { AchievementGrid } from './AchievementGrid'
import { bannerToken } from './banner'
import { MatchHistory } from './components/MatchHistory'
import { ProfileEditor } from './components/ProfileEditor'
import { ProfileHeader } from './components/ProfileHeader'
import styles from './Profile.module.css'
import { PlayerStats } from './stats/PlayerStats'
import { useProfileMutations } from './useProfileMutations'
import { formatWinRate } from './winRate'

const PAGE_SIZE = 20

export function Profile({ playerId }: { playerId: string }) {
  const navigate = useNavigate()
  const currentPlayer = useAppStore(s => s.player)
  const [page, setPage] = useState(0)
  const [editing, setEditing] = useState<'avatar' | 'profile' | null>(null)
  const [confirmBlock, setConfirmBlock] = useState(false)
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
  const { block, unblock, isBlocked, blockedLoaded, blockedError, blockPending, unblockPending } =
    useBlockPlayer()
  const blocked = isBlocked(playerId)
  const targetName = profile?.username ?? playerId.slice(0, 8)
  // The block/unblock button is disabled while the request runs, so the
  // confirmation cannot hand focus back to it. Once the request settles,
  // focus returns to the same button (now Unblock, or Block after an error).
  const actionRef = useRef<HTMLButtonElement>(null)
  const refocusAction = useRef(false)
  const wasBlockPending = useRef(false)
  useEffect(() => {
    if (wasBlockPending.current && !blockPending && refocusAction.current) {
      refocusAction.current = false
      actionRef.current?.focus()
    }
    wasBlockPending.current = blockPending
  }, [blockPending])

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
          {/* Wait for the block list, so a blocked player never shows Block.
              If it failed, Block stays available: blocking is idempotent. */}
          {!isOwnProfile && currentPlayer && (blockedLoaded || blockedError) && (
            <div className={styles.profileActions}>
              {blocked ? (
                <button
                  ref={actionRef}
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
                  ref={actionRef}
                  type='button'
                  className={`btn btn-ghost btn-sm ${styles.blockBtn}`}
                  onClick={() => setConfirmBlock(true)}
                  disabled={blockPending}
                  {...testId('profile-block-btn')}
                >
                  {blockPending ? t('profile.blocking') : t('profile.block')}
                </button>
              )}
            </div>
          )}
          {confirmBlock && (
            <ConfirmDialog
              title={t('friends.blockTitle', { username: targetName })}
              message={<p>{t('dm.blockBody', { username: targetName })}</p>}
              confirmLabel={t('profile.block')}
              onConfirm={() => {
                setConfirmBlock(false)
                refocusAction.current = true
                block({ targetId: playerId, username: targetName, avatar: profile?.avatar })
              }}
              onCancel={() => setConfirmBlock(false)}
              testId='profile-block-dialog'
            />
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
              {/* A forfeit is a loss here, as in the per game record, so the
                  shown counts add up to the win rate. */}
              <span className={styles.statValue} {...testId('stats-losses')}>
                {stats.losses + stats.forfeits}
              </span>
            </div>
            <div className={styles.statDivider} />
            <div className={styles.stat}>
              <span className={styles.statLabel}>{t('profile.draws')}</span>
              <span className={styles.statValue}>{stats.draws}</span>
            </div>
            <div className={styles.statDivider} />
            <div className={styles.stat}>
              <span className={styles.statLabel}>{t('profile.winRate')}</span>
              <span className={styles.statValue} {...testId('stats-win-rate')}>
                {formatWinRate(stats)}
              </span>
            </div>
          </div>
        )}

        <PlayerStats playerId={playerId} headingClassName={styles.sectionTitle} />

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
