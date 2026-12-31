import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import type { GameMatchSummary, SummaryBodyProps, SummaryResult } from '@/ui/summary'
import { testId } from '@/utils/testId'
import { endLine } from './endLine'
import styles from './MatchSummary.module.css'
import { SealTrack } from './SealToken'
import { TileTrack } from './TileTrack'
import type { ForgedProvenanceState } from './types'

function reason(
  state: ForgedProvenanceState,
  _result: SummaryResult,
  name: (id: string) => string,
  t: TFunction,
) {
  // A session the platform ended (a surrender) may not reach the game's end.
  if (state.phase !== 'over') return null
  return endLine(t, state, name)
}

/** Every dealer's seals and crates left, the winner first. */
function Body({ state, localPlayerId, getUsername }: SummaryBodyProps<ForgedProvenanceState>) {
  const { t } = useTranslation()
  const name = (id: string) => (id === localPlayerId ? t('forgedprovenance.you') : getUsername(id))
  const everyone = [...state.players, ...state.withdrawn]
  const order = state.winner_id
    ? [state.winner_id, ...everyone.filter(p => p !== state.winner_id)]
    : everyone
  return (
    <div className={styles.root}>
      <ul className={styles.rows} aria-label={t('forgedprovenance.finalTable')}>
        {order.map(p => (
          <li
            key={p}
            className={styles.row}
            data-winner={p === state.winner_id || undefined}
            {...testId(`fp-summary-${p}`)}
          >
            <span className={styles.who}>
              {name(p)}
              {p === state.winner_id && (
                <span className={styles.mark}>{t('forgedprovenance.winnerMark')}</span>
              )}
              {state.eliminated.includes(p) && (
                <span className={styles.mark}>{t('forgedprovenance.out')}</span>
              )}
              {state.withdrawn.includes(p) && (
                <span className={styles.mark}>{t('forgedprovenance.withdrawnMark')}</span>
              )}
            </span>
            <span className={styles.pieces}>
              <TileTrack
                owned={state.tile_counts[p] ?? 0}
                label={t('forgedprovenance.tilesOwned', { count: state.tile_counts[p] ?? 0 })}
              />
              <SealTrack
                count={state.seals[p] ?? 0}
                label={t('forgedprovenance.sealsOf', { count: state.seals[p] ?? 0 })}
              />
            </span>
          </li>
        ))}
      </ul>
      <p className={styles.rounds}>{t('forgedprovenance.roundsPlayed', { count: state.round })}</p>
    </div>
  )
}

/** @package */
export const forgedProvenanceSummary: GameMatchSummary<ForgedProvenanceState> = {
  reason,
  Body,
}
