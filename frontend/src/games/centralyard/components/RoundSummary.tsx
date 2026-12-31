import { useTranslation } from 'react-i18next'
import { SummaryDialog } from '@/ui/summary'
import { testId } from '@/utils/testId'
import { RoundBreakdown, type RoundResult, roundReason } from './RoundBreakdown'

interface Props {
  result: RoundResult
  players: string[]
  localPlayerId: string
  getUsername: (id: string) => string
  sealsToWin: number
  onDismiss: () => void
}

/**
 * End of round scoring breakdown (section 7) on the shared summary shell.
 * The end of the match is the platform's match summary, not this dialog.
 * @package
 */
export function RoundSummary({
  result,
  players,
  localPlayerId,
  getUsername,
  sealsToWin,
  onDismiss,
}: Props) {
  const { t } = useTranslation()
  const winner = result.winner_id

  let headline = t('centralyard.summary.tie')
  if (winner === localPlayerId) headline = t('centralyard.summary.youWinRound')
  else if (winner) headline = t('centralyard.summary.roundWinner', { name: getUsername(winner) })

  let tone: 'win' | 'loss' | 'draw' | 'neutral' = 'draw'
  if (winner && players.includes(localPlayerId)) tone = winner === localPlayerId ? 'win' : 'loss'
  else if (winner) tone = 'neutral'

  return (
    <SummaryDialog
      kicker={t('centralyard.summary.title', { n: result.round })}
      title={headline}
      reason={roundReason(result, t)}
      tone={tone}
      onClose={onDismiss}
      testId='cy-round-summary'
      actions={
        <button
          type='button'
          className='btn btn-primary'
          onClick={onDismiss}
          {...testId('cy-summary-continue')}
        >
          {t('centralyard.summary.continue')}
        </button>
      }
    >
      <RoundBreakdown
        result={result}
        players={players}
        getUsername={getUsername}
        sealsToWin={sealsToWin}
      />
    </SummaryDialog>
  )
}
