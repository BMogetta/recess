import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { testId } from '@/utils/testId'
import styles from './RoundBreakdown.module.css'
import type { CentralYardState } from './types'

/** @package */
export type RoundResult = NonNullable<CentralYardState['last_round']>

/** Why a round ended, and the tie-break that decided it if not points. @package */
export function roundReason(result: RoundResult, t: TFunction): string {
  const base = t(`centralyard.summary.reason.${result.reason}`)
  return result.winner_id && result.decided_by !== 'points'
    ? `${base} · ${t(`centralyard.summary.decidedBy.${result.decided_by}`)}`
    : base
}

interface Props {
  result: RoundResult
  players: string[]
  getUsername: (id: string) => string
  sealsToWin: number
}

/** Scoring breakdown of one round (section 7), one column per player. @package */
export function RoundBreakdown({ result, players, getUsername, sealsToWin }: Props) {
  const { t } = useTranslation()
  const winner = result.winner_id
  return (
    <table className={styles.table} {...testId('cy-round-breakdown')}>
      <caption className={styles.srOnly}>{t('centralyard.summary.breakdown')}</caption>
      <thead>
        <tr>
          <th scope='col'>
            <span className={styles.srOnly}>{t('centralyard.summary.player')}</span>
          </th>
          {players.map(id => (
            <th key={id} scope='col' data-winner={id === winner || undefined}>
              {getUsername(id)}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        <Row
          label={t('centralyard.summary.goods')}
          players={players}
          cell={id => result.scores[id]?.goods ?? 0}
        />
        <Row
          label={t('centralyard.summary.bonus')}
          players={players}
          cell={id => {
            const values = (result.earned[id]?.bonus ?? []).map(b => b.value ?? '?')
            const sum = result.scores[id]?.bonus ?? 0
            return values.length > 0 ? `${sum} (${values.join(' + ')})` : sum
          }}
        />
        <Row
          label={t('centralyard.summary.yardControl')}
          players={players}
          cell={id => result.scores[id]?.yard_control ?? 0}
        />
        <Row
          label={t('centralyard.summary.total')}
          players={players}
          cell={id => result.scores[id]?.total ?? 0}
          strong={true}
        />
        <Row
          label={t('centralyard.summary.bonusTokens')}
          players={players}
          cell={id => result.scores[id]?.bonus_tokens ?? 0}
        />
        <Row
          label={t('centralyard.summary.goodsTokens')}
          players={players}
          cell={id => result.scores[id]?.goods_tokens ?? 0}
        />
        <Row
          label={t('centralyard.summary.seals')}
          players={players}
          cell={id => `${result.seals[id] ?? 0}/${sealsToWin}`}
        />
      </tbody>
    </table>
  )
}

function Row({
  label,
  players,
  cell,
  strong = false,
}: {
  label: string
  players: string[]
  cell: (id: string) => string | number
  strong?: boolean
}) {
  return (
    <tr data-strong={strong || undefined}>
      <th scope='row'>{label}</th>
      {players.map(id => (
        <td key={id}>{cell(id)}</td>
      ))}
    </tr>
  )
}
