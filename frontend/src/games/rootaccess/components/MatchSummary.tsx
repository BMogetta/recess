import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import type { GameMatchSummary, SummaryBodyProps, SummaryResult } from '@/ui/summary'
import { testId } from '@/utils/testId'
import styles from './MatchSummary.module.css'
import type { RootAccessState } from './RootAccess'
import { RoundStandings } from './RoundStandings'
import { tokensToWinFor } from './tokens'

function target(state: RootAccessState): number {
  return state.tokens_to_win ?? tokensToWinFor(state.players.length)
}

function reason(
  state: RootAccessState,
  _result: SummaryResult,
  _name: (id: string) => string,
  t: TFunction,
) {
  const winner = state.game_winner_id
  if (!winner || (state.tokens[winner] ?? 0) < target(state)) return null
  return t('rootaccess.summary.reasonTokens', { n: target(state) })
}

/** Who took the last round, and every player's Access Tokens. */
function Body({ state, result, getUsername }: SummaryBodyProps<RootAccessState>) {
  const { t } = useTranslation()
  const goal = target(state)
  // A surrender or withdrawal ends the session mid-round: the last finished
  // round and its bonus did not decide the match then.
  const ended = state.phase === 'game_over'
  const winner = state.game_winner_id || result.winnerId
  const bonus = ended ? (state.last_round_backdoor_bonus_by ?? []) : []
  const rows = state.players.map(id => ({
    id,
    username: getUsername(id),
    tokens: state.tokens[id] ?? 0,
    tokensToWin: goal,
    isWinner: id === winner,
    earnedBackdoorBonus: bonus.length === 1 && bonus[0] === id,
  }))
  const lastRound = ended ? state.round_winner_id : null
  return (
    <div className={styles.root}>
      {lastRound && (
        <p className={styles.lastRound} {...testId('ra-summary-last-round')}>
          {t('rootaccess.summary.lastRound', { name: getUsername(lastRound) })}
        </p>
      )}
      <RoundStandings rows={rows} winnerTag={t('rootaccess.summary.matchWinnerTag')} />
    </div>
  )
}

/** @package */
export const rootAccessSummary: GameMatchSummary<RootAccessState> = { reason, Body }
