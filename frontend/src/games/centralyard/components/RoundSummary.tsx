import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { useFocusTrap } from '@/hooks/useFocusTrap'
import { testId } from '@/utils/testId'
import styles from './RoundSummary.module.css'
import type { CentralYardState } from './types'

type RoundResult = NonNullable<CentralYardState['last_round']>

interface Props {
  result: RoundResult
  players: string[]
  getUsername: (id: string) => string
  /** Set when this round ended the match. */
  matchWinnerId: string | null
  matchOver: boolean
  sealsToWin: number
  onDismiss: () => void
}

/** End-of-round scoring breakdown (section 7), with the match result when it is over. @package */
export function RoundSummary({
  result,
  players,
  getUsername,
  matchWinnerId,
  matchOver,
  sealsToWin,
  onDismiss,
}: Props) {
  const { t } = useTranslation()
  const trapRef = useFocusTrap<HTMLDivElement>()
  const winner = result.winner_id

  let headline = t('centralyard.summary.tie')
  if (winner) headline = t('centralyard.summary.roundWinner', { name: getUsername(winner) })
  let matchLine: string | null = null
  if (matchOver) {
    matchLine = matchWinnerId
      ? t('centralyard.summary.matchWinner', { name: getUsername(matchWinnerId) })
      : t('centralyard.summary.matchDraw')
  }

  // Portaled to <body> so the GameViewport size container cannot clip it.
  return createPortal(
    <div className={styles.overlay}>
      <div
        ref={trapRef}
        className={styles.modal}
        role='dialog'
        aria-modal='true'
        aria-labelledby='cy-summary-title'
        aria-describedby='cy-summary-headline'
        {...testId('cy-round-summary')}
      >
        <header className={styles.header}>
          <span className={styles.kicker} id='cy-summary-title'>
            {t('centralyard.summary.title', { n: result.round })}
          </span>
          <h2 className={styles.headline} id='cy-summary-headline'>
            {headline}
          </h2>
          <span className={styles.reason}>
            {t(`centralyard.summary.reason.${result.reason}`)}
            {winner && result.decided_by !== 'points'
              ? ` · ${t(`centralyard.summary.decidedBy.${result.decided_by}`)}`
              : ''}
          </span>
          {matchLine && (
            <p className={styles.match} {...testId('cy-summary-match')}>
              {matchLine}
            </p>
          )}
        </header>

        <table className={styles.table}>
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

        <footer className={styles.footer}>
          <button
            type='button'
            className='btn btn-primary'
            onClick={onDismiss}
            {...testId('cy-summary-continue')}
          >
            {t('centralyard.summary.continue')}
          </button>
        </footer>
      </div>
    </div>,
    document.body,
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
