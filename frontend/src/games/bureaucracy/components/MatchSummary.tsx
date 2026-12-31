import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import type { GameMatchSummary, SummaryBodyProps, SummaryResult } from '@/ui/summary'
import { testId } from '@/utils/testId'
import { endLine } from './endLine'
import { LiabilityTray } from './LiabilityTray'
import styles from './MatchSummary.module.css'
import { type BureaucracyState, isDossierType } from './types'

function typeNameOf(t: TFunction) {
  return (type: string) => (isDossierType(type) ? t(`bureaucracy.types.${type}`) : type)
}

function reason(
  state: BureaucracyState,
  _result: SummaryResult,
  name: (id: string) => string,
  t: TFunction,
) {
  // A session the platform ended (a surrender) may not reach the game's end.
  if (state.phase !== 'over') return null
  return endLine(t, state, name, typeNameOf(t))
}

/** Every clerk's final Liability Tray, the loser first and marked. */
function Body({ state, localPlayerId, getUsername }: SummaryBodyProps<BureaucracyState>) {
  const { t } = useTranslation()
  const name = (id: string) => (id === localPlayerId ? t('bureaucracy.you') : getUsername(id))
  const everyone = [...state.players, ...state.withdrawn]
  const order = state.loser_id
    ? [state.loser_id, ...everyone.filter(p => p !== state.loser_id)]
    : everyone
  return (
    <div className={styles.root}>
      <ul className={styles.trays} aria-label={t('bureaucracy.finalTrays')}>
        {order.map(p => (
          <li
            key={p}
            className={styles.row}
            data-loser={p === state.loser_id || undefined}
            {...testId(`bu-summary-${p}`)}
          >
            <span className={styles.who}>
              {name(p)}
              {p === state.loser_id && (
                <span className={styles.mark}>{t('bureaucracy.loserMark')}</span>
              )}
              {state.withdrawn.includes(p) && (
                <span className={styles.mark}>{t('bureaucracy.withdrawnMark')}</span>
              )}
            </span>
            <LiabilityTray cards={state.trays[p] ?? []} owner={name(p)} />
          </li>
        ))}
      </ul>
      <p className={styles.rounds}>
        {t('bureaucracy.roundsPlayed', { count: state.rounds_played })}
      </p>
    </div>
  )
}

/** @package */
export const bureaucracySummary: GameMatchSummary<BureaucracyState> = {
  reason,
  Body,
}
