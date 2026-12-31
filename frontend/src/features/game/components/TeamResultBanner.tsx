import { useTranslation } from 'react-i18next'
import { testId } from '@/utils/testId'
import styles from '../Game.module.css'
import { type TeamResult, teamOutcomeLabel, teamRatingLabel } from '../team-result'

interface Props {
  gameId: string
  team: TeamResult
  /** A solo run: the outcome reads without "team". */
  solo?: boolean
}

/**
 * Team result of a finished cooperative game: everyone won or lost
 * together, so it replaces the per-player win/lose message.
 */
export function TeamResultBanner({ gameId, team, solo = false }: Props) {
  const { t } = useTranslation()
  const rating = teamRatingLabel(t, gameId, team)
  return (
    <section
      className={styles.teamResult}
      data-outcome={team.outcome}
      aria-label={t(solo ? 'game.solo.title' : 'game.team.title')}
      {...testId('team-result')}
    >
      <span className={styles.teamResultOutcome} {...testId('team-result-outcome')}>
        {teamOutcomeLabel(t, team, solo)}
      </span>
      <span className={styles.teamResultScore} {...testId('team-result-score')}>
        {t('game.team.score', { score: team.score, max: team.max_score })}
      </span>
      {rating && (
        <span className={styles.teamResultRating} {...testId('team-result-rating')}>
          {rating}
        </span>
      )}
    </section>
  )
}
