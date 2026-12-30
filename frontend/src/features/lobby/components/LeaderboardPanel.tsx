import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { leaderboard } from '@/features/lobby/api'
import { keys } from '@/lib/queryClient'
import type { LeaderboardEntry } from '@/lib/schema-generated.zod'
import { Avatar } from '@/ui/avatar'
import { testId } from '@/utils/testId'
import styles from './LeaderboardPanel.module.css'
import { LeaderboardSkeleton } from './LeaderboardSkeleton'

interface Props {
  gameId: string
}

/** Short column label shown on screen, with the full name for assistive tech. */
function ColumnHeader({
  short,
  full,
  numeric = true,
  secondary = false,
}: {
  short: string
  full: string
  numeric?: boolean
  secondary?: boolean
}) {
  const className = [numeric && styles.num, secondary && styles.secondary].filter(Boolean).join(' ')
  return (
    <th scope='col' className={className || undefined} title={full}>
      <span aria-hidden='true'>{short}</span>
      <span className={styles.srOnly}>{full}</span>
    </th>
  )
}

/** Wins over decided-or-drawn games (W + L + D), rounded to a whole percent. */
function winRate(entry: Pick<LeaderboardEntry, 'wins' | 'losses' | 'draws'>): string {
  const games = entry.wins + entry.losses + entry.draws
  if (games <= 0) return '\u2013'
  return `${Math.round((entry.wins / games) * 100)}%`
}

export function LeaderboardPanel({ gameId }: Props) {
  const { t } = useTranslation()
  const [includeBots, setIncludeBots] = useState(false)
  const { data: entries = [], isLoading } = useQuery({
    queryKey: keys.leaderboard(gameId, includeBots),
    queryFn: () => leaderboard.get(gameId, 20, includeBots),
    enabled: !!gameId,
    // Ratings change after every ranked game. With the app-wide 30s
    // staleTime, a player back from a game (or switching games) kept seeing
    // the board cached before it, e.g. "No ranked games played yet" right
    // after the game that qualified them, until the next 60s poll.
    staleTime: 0,
    refetchInterval: 60_000, // poll every 60s
  })

  return (
    <section className={styles.section}>
      <header className={styles.header}>
        <h2 className={styles.title}>{t('lobby.leaderboard.title')}</h2>
        <label className={styles.toggle} {...testId('leaderboard-include-bots')}>
          <input
            type='checkbox'
            checked={includeBots}
            onChange={e => setIncludeBots(e.target.checked)}
          />
          <span>{t('lobby.leaderboard.showBots')}</span>
        </label>
      </header>

      {isLoading ? (
        <LeaderboardSkeleton />
      ) : entries.length === 0 ? (
        <p className={styles.empty}>{t('lobby.leaderboard.empty')}</p>
      ) : (
        <div className={styles.tableScroll}>
          <table {...testId('leaderboard-table')} className={styles.table}>
            <thead>
              <tr>
                <ColumnHeader short='#' full={t('lobby.leaderboard.rank')} numeric={false} />
                <th scope='col' className={styles.playerCol}>
                  {t('lobby.leaderboard.player')}
                </th>
                <th scope='col'>{t('lobby.leaderboard.rating')}</th>
                <ColumnHeader
                  short={t('lobby.leaderboard.gamesShort')}
                  full={t('lobby.leaderboard.games')}
                  secondary={true}
                />
                <ColumnHeader
                  short={t('lobby.leaderboard.winsShort')}
                  full={t('lobby.leaderboard.wins')}
                  secondary={true}
                />
                <ColumnHeader
                  short={t('lobby.leaderboard.lossesShort')}
                  full={t('lobby.leaderboard.losses')}
                  secondary={true}
                />
                <ColumnHeader
                  short={t('lobby.leaderboard.drawsShort')}
                  full={t('lobby.leaderboard.draws')}
                  secondary={true}
                />
                <ColumnHeader
                  short={t('lobby.leaderboard.winRateShort')}
                  full={t('lobby.leaderboard.winRate')}
                />
              </tr>
            </thead>
            <tbody>
              {entries.map((e: LeaderboardEntry) => (
                <tr key={e.player_id} {...testId('leaderboard-row')}>
                  <td className={styles.rank}>{e.rank}</td>
                  <td>
                    <Link
                      to='/profile/$playerId'
                      params={{ playerId: e.player_id }}
                      className={styles.player}
                    >
                      <Avatar playerId={e.player_id} spec={e.avatar ?? null} size='xs' />
                      <span className={styles.playerName}>{e.username}</span>
                      {e.is_bot && (
                        <span className={styles.botBadge}>
                          {t('room.bot')}
                          {e.bot_profile && (
                            <>
                              <span className={styles.botBadgeSep} aria-hidden='true'>
                                ·
                              </span>
                              <span className={styles.botBadgeProfile}>{e.bot_profile}</span>
                            </>
                          )}
                        </span>
                      )}
                    </Link>
                  </td>
                  <td className={styles.rating}>{Math.round(e.display_rating)}</td>
                  <td
                    className={`${styles.num} ${styles.secondary}`}
                    {...testId(`leaderboard-games-${e.player_id}`)}
                  >
                    {e.games_played}
                  </td>
                  <td
                    className={`${styles.num} ${styles.secondary} ${styles.win}`}
                    {...testId(`leaderboard-wins-${e.player_id}`)}
                  >
                    {e.wins}
                  </td>
                  <td
                    className={`${styles.num} ${styles.secondary} ${styles.loss}`}
                    {...testId(`leaderboard-losses-${e.player_id}`)}
                  >
                    {e.losses}
                  </td>
                  <td
                    className={`${styles.num} ${styles.secondary}`}
                    {...testId(`leaderboard-draws-${e.player_id}`)}
                  >
                    {e.draws}
                  </td>
                  <td className={styles.num} {...testId(`leaderboard-winrate-${e.player_id}`)}>
                    {winRate(e)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
