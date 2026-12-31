import type { TFunction } from 'i18next'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { GAME_SUMMARIES } from '@/games/registry'
import { SummaryDialog, type SummaryTone } from '@/ui/summary'
import { testId } from '@/utils/testId'
import type { RatingChange } from '../hooks/useRatingChange'
import { type TeamResult, teamOutcomeLabel } from '../team-result'

/** How the session ended, as the game over flow reports it. */
export interface MatchResult {
  winnerId: string | null
  isDraw: boolean
  /** Set only for sessions against the game (cooperative games, solo runs). */
  team: TeamResult | null
  /** A solo run: one player against the game, never rated. */
  solo?: boolean
}

export interface MatchSummaryProps {
  gameId: string
  /** The game's final state (`gameData.data`). */
  state: unknown
  players: { id: string; username: string }[]
  localPlayerId: string
  isSpectator: boolean
  result: MatchResult
  /** Ranked participants only; null hides the line. */
  rating: RatingChange | null
  actions: ReactNode
  onClose: () => void
}

function headline(
  t: TFunction,
  result: MatchResult,
  localPlayerId: string,
  isSpectator: boolean,
  name: (id: string) => string,
): { title: string; tone: SummaryTone } {
  if (result.team) {
    const tone: SummaryTone =
      result.team.outcome === 'victory'
        ? 'win'
        : result.team.outcome === 'defeat'
          ? 'loss'
          : 'neutral'
    return { title: teamOutcomeLabel(t, result.team, result.solo), tone }
  }
  if (result.isDraw) return { title: t('game.summary.draw'), tone: 'draw' }
  if (result.winnerId && result.winnerId === localPlayerId && !isSpectator) {
    return { title: t('game.summary.youWon'), tone: 'win' }
  }
  if (result.winnerId) {
    return {
      title: t('game.summary.playerWon', { name: name(result.winnerId) }),
      tone: isSpectator ? 'neutral' : 'loss',
    }
  }
  return { title: t('game.gameOver'), tone: 'neutral' }
}

/** Signed whole-number delta: "+16", "-8", "0". */
function signed(n: number): string {
  return n > 0 ? `+${n}` : String(n)
}

function RatingLine({ rating }: { rating: RatingChange }) {
  const { t } = useTranslation()
  if (rating.status === 'ready') {
    return (
      <span {...testId('match-summary-rating-change')}>
        {t('game.summary.rating', {
          before: rating.before,
          after: rating.after,
          delta: signed(rating.after - rating.before),
        })}
      </span>
    )
  }
  return (
    <span>
      {rating.status === 'pending'
        ? t('game.summary.ratingPending')
        : t('game.summary.ratingUnavailable')}
    </span>
  )
}

/**
 * End of match summary: the shared shell with the platform headline (winner
 * or team outcome), the game's reason and body, the ranked rating change and
 * the game over actions.
 */
export function MatchSummary({
  gameId,
  state,
  players,
  localPlayerId,
  isSpectator,
  result,
  rating,
  actions,
  onClose,
}: MatchSummaryProps) {
  const { t } = useTranslation()
  const name = (id: string) => players.find(p => p.id === id)?.username ?? id.slice(0, 8)
  const { title, tone } = headline(t, result, localPlayerId, isSpectator, name)
  const game = GAME_SUMMARIES[gameId]
  const reason = game?.reason?.(state, result, name, t) ?? null
  const Body = game?.Body
  // A solo run is never rated; its score takes the result line (the dialog's
  // rating slot) instead.
  const soloScore =
    result.solo && result.team ? (
      <span {...testId('match-summary-score')}>
        {t('game.summary.soloScore', { score: result.team.score, max: result.team.max_score })}
      </span>
    ) : null

  return (
    <SummaryDialog
      kicker={t(result.solo ? 'game.summary.soloOver' : 'game.summary.matchOver')}
      title={title}
      reason={reason}
      tone={tone}
      rating={rating ? <RatingLine rating={rating} /> : (soloScore ?? undefined)}
      actions={actions}
      onClose={onClose}
      testId='match-summary'
    >
      {Body && state ? (
        <Body state={state} result={result} localPlayerId={localPlayerId} getUsername={name} />
      ) : null}
    </SummaryDialog>
  )
}
