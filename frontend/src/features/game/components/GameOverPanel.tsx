import { type ComponentProps, useEffect, useState } from 'react'
import { GameOverActions } from './GameOverActions'
import { MatchSummary, type MatchSummaryProps } from './MatchSummary'
import { TeamResultBanner } from './TeamResultBanner'

type ActionProps = Omit<ComponentProps<typeof GameOverActions>, 'onShowSummary'>

interface Props extends Omit<MatchSummaryProps, 'actions' | 'onClose'> {
  actions: ActionProps
  /** How long the final board shows before the summary opens. */
  revealDelayMs?: number
}

/** Long enough to see the move that ended the game before the dialog covers it. */
const REVEAL_DELAY_MS = 1200

/**
 * Everything a finished session shows: the match summary dialog with the
 * game over actions, and once the player closes it (to look at the final
 * board), the team result banner and the same actions under the board with
 * a button to reopen the summary. Only one copy of the actions is mounted
 * at a time, so their test ids stay unique.
 */
export function GameOverPanel({ actions, revealDelayMs = REVEAL_DELAY_MS, ...summary }: Props) {
  // null: the final board is still showing, nothing else yet.
  const [open, setOpen] = useState<boolean | null>(revealDelayMs > 0 ? null : true)

  useEffect(() => {
    if (revealDelayMs <= 0) return
    const timer = window.setTimeout(() => setOpen(o => o ?? true), revealDelayMs)
    return () => window.clearTimeout(timer)
  }, [revealDelayMs])

  if (open === null) return null
  if (open) {
    return (
      <MatchSummary
        {...summary}
        actions={<GameOverActions {...actions} />}
        onClose={() => setOpen(false)}
      />
    )
  }
  return (
    <>
      {summary.result.team && (
        <TeamResultBanner
          gameId={summary.gameId}
          team={summary.result.team}
          solo={summary.result.solo}
        />
      )}
      <GameOverActions {...actions} onShowSummary={() => setOpen(true)} />
    </>
  )
}
