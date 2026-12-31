import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import type { GameMatchSummary, SummaryBodyProps, SummaryResult } from '@/ui/summary'
import { testId } from '@/utils/testId'
import { teamRatingKey } from './logic'
import styles from './MatchSummary.module.css'
import type { ContainmentProtocolState } from './types'

function reason(
  state: ContainmentProtocolState,
  result: SummaryResult,
  _name: (id: string) => string,
  t: TFunction,
) {
  if (state.end_reason) return t(`containmentprotocol.endReason.${state.end_reason}`)
  // The platform ended it (a surrender) without the game reaching its own end.
  return result.team ? t('containmentprotocol.endReason.abandoned') : null
}

/** Team outcome in detail: score, rating band and how far each system got. */
function Body({ state, result }: SummaryBodyProps<ContainmentProtocolState>) {
  const { t } = useTranslation()
  // The platform team result wins over the game state, which an abandoned
  // session leaves mid-game.
  const team = result.team
  const outcome = team?.outcome ?? (state.outcome || 'completed')
  const score = team?.score ?? state.score
  const max = team?.max_score ?? state.max_score
  const colorName = (c: string) => t(`containmentprotocol.colors.${c}`)
  return (
    <div className={styles.root}>
      <p className={styles.outcome} data-outcome={outcome} {...testId('cp-summary-outcome')}>
        {t(`containmentprotocol.outcome.${outcome}`)}
      </p>
      <p className={styles.score} {...testId('cp-summary-score')}>
        {t('containmentprotocol.finalScore', { score, max })}
      </p>
      <p className={styles.band} {...testId('cp-summary-rating')}>
        {t(teamRatingKey(score, max))}
      </p>
      <ul className={styles.systems} aria-label={t('containmentprotocol.systems')}>
        {state.colors.map(c => {
          const h = state.stacks[c] ?? 0
          return (
            <li key={c} className={styles.system} data-complete={h >= 5 || undefined}>
              <span>{colorName(c)}</span>
              <span className={styles.height}>
                <span className={styles.srOnly}>
                  {t('containmentprotocol.stack', { color: colorName(c), n: h })}
                </span>
                <span aria-hidden='true'>{h}/5</span>
              </span>
            </li>
          )
        })}
      </ul>
    </div>
  )
}

/** @package */
export const containmentProtocolSummary: GameMatchSummary<ContainmentProtocolState> = {
  reason,
  Body,
}
