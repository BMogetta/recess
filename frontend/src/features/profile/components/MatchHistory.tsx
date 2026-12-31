import { useTranslation } from 'react-i18next'
import type { MatchHistoryEntry } from '@/lib/schema-generated.zod'
import { testId } from '@/utils/testId'
import styles from '../Profile.module.css'

interface MatchHistoryProps {
  matches: MatchHistoryEntry[]
  total: number
  page: number
  pageSize: number
  isLoading: boolean
  onPageChange: (page: number) => void
  onViewReplay: (sessionId: string) => void
}

// A team result borrows the win/loss/draw badge colors.
const TEAM_OUTCOME_STYLE = { victory: 'win', defeat: 'loss', completed: 'draw' } as const

function formatDuration(secs?: number): string {
  if (secs == null) return '—'
  if (secs < 60) return `${secs}s`
  const m = Math.floor(secs / 60)
  const s = secs % 60
  return s > 0 ? `${m}m ${s}s` : `${m}m`
}

function formatDate(iso: string): string {
  const d = new Date(iso)
  return d.toLocaleDateString(undefined, { month: 'short', day: 'numeric' })
}

export function MatchHistory({
  matches,
  total,
  page,
  pageSize,
  isLoading,
  onPageChange,
  onViewReplay,
}: MatchHistoryProps) {
  const { t } = useTranslation()

  if (isLoading) {
    return (
      <div className={styles.loading}>
        <span className='pulse'>{t('profile.loadingMatches')}</span>
      </div>
    )
  }

  if (matches.length === 0) {
    return <div className={styles.empty}>{t('profile.noMatches')}</div>
  }

  const totalPages = Math.ceil(total / pageSize)

  return (
    <>
      <div className={styles.matchList}>
        {matches.map((match, i) => (
          <button
            key={match.id}
            {...testId(`match-row-${i}`)}
            type='button'
            className={styles.matchRow}
            style={{ animationDelay: `${i * 30}ms` }}
            onClick={() => onViewReplay(match.session_id)}
          >
            {match.team ? (
              <span
                className={styles.matchOutcome}
                data-outcome={TEAM_OUTCOME_STYLE[match.team.outcome]}
                {...testId(`match-team-${i}`)}
              >
                {t(
                  match.solo
                    ? `profile.soloOutcome.${match.team.outcome}`
                    : `game.team.${match.team.outcome}`,
                )}{' '}
                {match.team.score}/{match.team.max_score}
              </span>
            ) : (
              <span className={styles.matchOutcome} data-outcome={match.outcome}>
                {match.outcome}
              </span>
            )}
            <span className={styles.matchGame}>{match.game_id}</span>
            {match.solo ? (
              // A solo run has no opponent or teammate to name.
              <span className={styles.matchOpponent} {...testId(`match-solo-${i}`)}>
                <span className={styles.matchOpponentName}>{t('profile.solo')}</span>
              </span>
            ) : (
              <span className={styles.matchOpponent} {...testId(`match-opponent-${i}`)}>
                <span className={styles.matchVs}>
                  {match.team ? t('profile.with') : t('profile.vs')}
                </span>
                <span className={styles.matchOpponentName}>
                  {match.opponent_username ?? t('profile.unknownOpponent')}
                </span>
                {match.opponent_is_bot && (
                  <span className={styles.botBadge} {...testId(`match-opponent-bot-${i}`)}>
                    {t('room.bot')}
                    {match.opponent_bot_profile && (
                      <>
                        <span className={styles.botBadgeSep} aria-hidden='true'>
                          ·
                        </span>
                        <span className={styles.botBadgeProfile}>{match.opponent_bot_profile}</span>
                      </>
                    )}
                  </span>
                )}
              </span>
            )}
            <span className={styles.matchMeta}>
              <span>{formatDuration(match.duration_secs)}</span>
              <span>{formatDate(match.created_at)}</span>
            </span>
          </button>
        ))}
      </div>

      {totalPages > 1 && (
        <div className={styles.pagination}>
          <button
            type='button'
            className='btn btn-ghost'
            onClick={() => onPageChange(page - 1)}
            disabled={page === 0}
          >
            ← {t('common.prev')}
          </button>
          <span className={styles.pageInfo}>
            {t('profile.pageInfo', { current: page + 1, total: totalPages })}
          </span>
          <button
            type='button'
            className='btn btn-ghost'
            onClick={() => onPageChange(page + 1)}
            disabled={page >= totalPages - 1}
          >
            {t('common.next')} →
          </button>
        </div>
      )}
    </>
  )
}
