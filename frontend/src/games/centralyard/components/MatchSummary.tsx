import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import type { GameMatchSummary, SummaryBodyProps, SummaryResult } from '@/ui/summary'
import { testId } from '@/utils/testId'
import styles from './MatchSummary.module.css'
import { RoundBreakdown, roundReason } from './RoundBreakdown'
import type { CentralYardState } from './types'

/** The last round decided the match: the game itself ended it by scoring. */
function decidedByScoring(state: CentralYardState): boolean {
  return state.phase === 'game_over' && !state.forfeit && !!state.last_round
}

function reason(
  state: CentralYardState,
  _result: SummaryResult,
  name: (id: string) => string,
  t: TFunction,
) {
  if (state.forfeit) return t('centralyard.summary.reasonForfeit', { name: name(state.forfeit) })
  // A surrender ends the session without the game state ending: no reason of its own.
  if (!decidedByScoring(state) || !state.last_round) return null
  const round = roundReason(state.last_round, t)
  if (!state.winner_id) return t('centralyard.summary.reasonDraw', { round })
  return t('centralyard.summary.reasonMatch', { count: state.seals_to_win, round })
}

/** Respect Seals per player and the scoring of the deciding round. */
function Body({ state, result, getUsername }: SummaryBodyProps<CentralYardState>) {
  const { t } = useTranslation()
  const last = decidedByScoring(state) ? (state.last_round ?? null) : null
  const seals = state.seals ?? {}
  const winner = state.winner_id || result.winnerId
  return (
    <div className={styles.root}>
      <ul className={styles.seals} {...testId('cy-summary-seals')}>
        {state.players.map(id => (
          <li key={id} data-winner={id === winner || undefined}>
            {t('centralyard.summary.sealsOf', {
              name: getUsername(id),
              n: seals[id] ?? 0,
              count: state.seals_to_win,
            })}
          </li>
        ))}
      </ul>
      {last && (
        <section className={styles.round} aria-labelledby='cy-match-round'>
          <h3 id='cy-match-round' className={styles.roundTitle}>
            {t('centralyard.summary.title', { n: last.round })}
          </h3>
          <RoundBreakdown
            result={last}
            players={state.players}
            getUsername={getUsername}
            sealsToWin={state.seals_to_win}
          />
        </section>
      )}
    </div>
  )
}

/** @package */
export const centralYardSummary: GameMatchSummary<CentralYardState> = { reason, Body }
