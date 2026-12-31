import { useQuery } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { PlayerGameStats } from '@/lib/schema-generated.zod'
import { testId } from '@/utils/testId'
import { playerStatsApi, statsKeys } from './api'
import styles from './PlayerStats.module.css'
import { RatingChart } from './RatingChart'

interface Props {
  playerId: string
  /** Class of the section heading, shared with the profile's other sections. */
  headingClassName?: string
}

/**
 * Per game stats on the profile: pick a game, see its record and streaks
 * (game-server) and its rating history (rating-service).
 */
export function PlayerStats({ playerId, headingClassName }: Props) {
  const { t } = useTranslation()
  const headingId = useId()
  const [picked, setPicked] = useState<string | null>(null)

  const { data, isLoading, isError } = useQuery({
    queryKey: statsKeys.games(playerId),
    queryFn: () => playerStatsApi.games(playerId),
    staleTime: 30_000,
  })
  const games = data?.games ?? []
  const current = games.find(g => g.game_id === picked) ?? games[0]

  return (
    <section aria-labelledby={headingId} className={styles.root} {...testId('player-stats')}>
      <h2 id={headingId} className={headingClassName}>
        {t('profile.stats.title')}
      </h2>

      {isLoading ? (
        <p className={styles.muted}>{t('profile.stats.loading')}</p>
      ) : isError ? (
        <p className={styles.muted} role='alert'>
          {t('profile.stats.loadFailed')}
        </p>
      ) : !current ? (
        <p className={styles.muted} {...testId('player-stats-empty')}>
          {t('profile.stats.noGames')}
        </p>
      ) : (
        <div className={`card ${styles.card}`}>
          {games.length > 1 && (
            <fieldset className={styles.picker}>
              <legend className={styles.srOnly}>{t('profile.stats.pickGame')}</legend>
              {games.map(g => (
                <button
                  type='button'
                  key={g.game_id}
                  className={`btn btn-sm ${g.game_id === current.game_id ? 'btn-primary' : 'btn-ghost'}`}
                  aria-pressed={g.game_id === current.game_id}
                  onClick={() => setPicked(g.game_id)}
                  {...testId(`player-stats-game-${g.game_id}`)}
                >
                  {gameName(t, g.game_id)}
                </button>
              ))}
            </fieldset>
          )}
          <GameRecord stats={current} />
          <RatingHistory playerId={playerId} gameId={current.game_id} />
        </div>
      )}
    </section>
  )
}

type T = ReturnType<typeof useTranslation>['t']

function gameName(t: T, gameId: string): string {
  return t(`lobby.gameNames.${gameId}`, { defaultValue: gameId })
}

function GameRecord({ stats }: { stats: PlayerGameStats }) {
  const { t } = useTranslation()
  const winRate =
    stats.win_rate === undefined
      ? t('profile.stats.noWinRate')
      : `${Math.round(stats.win_rate * 100)}%`
  const tiles: [key: string, label: string, value: string | number][] = [
    ['played', t('profile.stats.played'), stats.games_played],
    ['winrate', t('profile.winRate'), winRate],
    ['current', t('profile.stats.currentStreak'), stats.current_streak],
    ['best', t('profile.stats.bestStreak'), stats.best_streak],
  ]
  // Solo runs are counted apart from table play: only games with one show them.
  if (stats.solo > 0) {
    tiles.push(
      ['solo', t('profile.stats.solo'), stats.solo],
      ['best-solo', t('profile.stats.bestSoloScore'), stats.best_solo_score ?? 0],
    )
  }
  return (
    // Announces the new record when the player picks another game.
    <div aria-live='polite' {...testId(`player-stats-record-${stats.game_id}`)}>
      <h3 className={styles.gameTitle}>{gameName(t, stats.game_id)}</h3>
      <dl className={styles.tiles}>
        {tiles.map(([key, label, value]) => (
          <div key={key} className={styles.tile}>
            <dt className={styles.tileLabel}>{label}</dt>
            <dd className={styles.tileValue} {...testId(`player-stats-${key}`)}>
              {value}
            </dd>
          </div>
        ))}
      </dl>
      <p className={styles.record}>
        {t(stats.cooperative > 0 ? 'profile.stats.recordCoop' : 'profile.stats.record', {
          wins: stats.wins,
          losses: stats.losses + stats.forfeits,
          draws: stats.draws,
          coop: stats.cooperative,
        })}
      </p>
    </div>
  )
}

function RatingHistory({ playerId, gameId }: { playerId: string; gameId: string }) {
  const { t } = useTranslation()
  const { data, isLoading, isError } = useQuery({
    queryKey: statsKeys.ratingHistory(playerId, gameId),
    queryFn: () => playerStatsApi.ratingHistory(playerId, gameId),
    staleTime: 30_000,
  })

  return (
    <div className={styles.rating} {...testId('rating-history')}>
      <h3 className={styles.subTitle}>{t('profile.stats.ratingHistory')}</h3>
      {isLoading ? (
        <p className={styles.muted}>{t('profile.stats.loading')}</p>
      ) : isError ? (
        <p className={styles.muted} role='alert'>
          {t('profile.stats.loadFailed')}
        </p>
      ) : !data || data.points.length === 0 ? (
        <p className={styles.muted} {...testId('rating-history-empty')}>
          {t('profile.stats.noRatedGames')}
        </p>
      ) : (
        <RatingChart points={data.points} startRating={data.start_rating} total={data.total} />
      )}
    </div>
  )
}
