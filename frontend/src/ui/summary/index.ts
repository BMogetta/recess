import type { TFunction } from 'i18next'
import type { FC } from 'react'

export { SummaryDialog, type SummaryDialogProps, type SummaryTone } from './SummaryDialog'

/** How the session ended, as the platform reports it. It is the truth when
 * the game state never reached its own end (a surrender, an abandoned
 * cooperative game). */
export interface SummaryResult {
  winnerId: string | null
  isDraw: boolean
  team: { outcome: 'victory' | 'defeat' | 'completed'; score: number; max_score: number } | null
}

/** What a game's match summary body receives. */
export interface SummaryBodyProps<S> {
  state: S
  result: SummaryResult
  localPlayerId: string
  /** Display name of a player id (bots get their display name). */
  getUsername: (id: string) => string
}

/**
 * A game's part of the end of match summary: the reason line under the
 * headline and the body. The platform supplies the shell, the headline
 * (winner or draw), the rating change and the actions.
 */
export interface GameMatchSummary<S> {
  reason?: (
    state: S,
    result: SummaryResult,
    getUsername: (id: string) => string,
    t: TFunction,
  ) => string | null
  Body?: FC<SummaryBodyProps<S>>
}
