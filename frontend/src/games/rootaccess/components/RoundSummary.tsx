import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { SummaryDialog, type SummaryTone } from '@/ui/summary'
import { testId } from '@/utils/testId'
import { RoundStandings, type StandingRow } from './RoundStandings'
import styles from './RoundSummary.module.css'

interface Props {
  round: number
  winnerId: string | null
  players: StandingRow[]
  localPlayerId: string
  /** Auto-dismiss after this many ms. Default 4000. */
  autoDismissMs?: number
  onDismiss: () => void
}

const AUTO_DISMISS_MS = 4000

/**
 * End of round summary on the shared shell. It closes by itself after a
 * few seconds (the next round is already dealt) or on Continue / Escape.
 * @package
 */
export function RoundSummary({
  round,
  winnerId,
  players,
  localPlayerId,
  autoDismissMs = AUTO_DISMISS_MS,
  onDismiss,
}: Props) {
  const { t } = useTranslation()
  const [remaining, setRemaining] = useState(autoDismissMs)
  // Kept in a ref so a parent re-render (a new inline callback) does not
  // restart the countdown.
  const dismissRef = useRef(onDismiss)
  dismissRef.current = onDismiss

  useEffect(() => {
    const interval = setInterval(() => {
      setRemaining(r => Math.max(0, r - 100))
    }, 100)
    return () => clearInterval(interval)
  }, [])

  useEffect(() => {
    if (remaining <= 0) dismissRef.current()
  }, [remaining])

  const winner = players.find(p => p.id === winnerId)
  let title = t('rootaccess.roundDrawn')
  if (winner && winner.id === localPlayerId) title = t('rootaccess.summary.youWinRound')
  else if (winner) title = t('rootaccess.winsRound', { name: winner.username })

  const seated = players.some(p => p.id === localPlayerId)
  let tone: SummaryTone = winner ? 'neutral' : 'draw'
  if (winner && seated) tone = winner.id === localPlayerId ? 'win' : 'loss'

  return (
    <SummaryDialog
      kicker={t('rootaccess.roundComplete', { n: round })}
      title={title}
      tone={tone}
      onClose={onDismiss}
      testId='ra-round-summary'
      actions={
        <button
          type='button'
          className='btn btn-ghost'
          onClick={onDismiss}
          {...testId('ra-summary-continue')}
        >
          {t('rootaccess.continue')}
        </button>
      }
      footer={
        <div className={styles.progressBar} aria-hidden='true'>
          <div
            className={styles.progressFill}
            style={{ width: `${(remaining / autoDismissMs) * 100}%` }}
          />
        </div>
      }
    >
      <RoundStandings rows={players} winnerTag={t('rootaccess.summary.roundWinnerTag')} />
    </SummaryDialog>
  )
}
