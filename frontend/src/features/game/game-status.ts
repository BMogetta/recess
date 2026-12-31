import type { TFunction } from 'i18next'
import { type TeamResult, teamSummary } from './team-result'

export interface GameStatusInput {
  gameId: string
  localPlayerId: string
  isSpectator: boolean
  isSuspended: boolean
  isMyTurn: boolean
  /** A solo run: there is no opponent, so no line may name one. */
  isSolo: boolean
  gameOver: {
    winnerId: string | null
    isDraw: boolean
    team: TeamResult | null
    /** The one loser of a game with no single winner (every other player won). */
    loserId?: string | null
    /** Set once the game ended, even when the result names no winner. */
    isOver?: boolean
  }
}

/** The game page's one-line status, read by screen readers and e2e. */
export function gameStatusText(t: TFunction, s: GameStatusInput): string {
  const { gameOver } = s
  // Against the game (cooperative or solo): everyone won or lost together.
  if (gameOver.team) return teamSummary(t, s.gameId, gameOver.team, s.isSolo)
  if (s.isSpectator) {
    if (s.isSuspended) return t('game.status.paused')
    if (gameOver.winnerId || gameOver.loserId) return t('game.gameOver')
    if (gameOver.isDraw) return t('game.draw')
    if (gameOver.isOver) return t('game.gameOver')
    return t('game.status.watching')
  }
  if (s.isSuspended) return t('game.status.paused')
  if (gameOver.winnerId) {
    return gameOver.winnerId === s.localPlayerId
      ? t('game.status.youWon')
      : t('game.status.youLost')
  }
  if (gameOver.loserId) {
    return gameOver.loserId === s.localPlayerId ? t('game.status.youLost') : t('game.status.youWon')
  }
  if (gameOver.isDraw) return t('game.draw')
  if (gameOver.isOver) return t('game.gameOver')
  if (s.isMyTurn) return t('game.yourTurn')
  return s.isSolo ? t('game.status.soloWaiting') : t('game.opponentTurn')
}

/**
 * Whether the pause button shows. game-server refuses a pause in a solo run
 * (no turn timer to stop, and a pause must not hold the run open past its
 * idle expiry), so it never shows there.
 */
export function canVotePause(s: {
  isSolo: boolean
  isSpectator: boolean
  isOver: boolean
  isSuspended: boolean
  votedPause: boolean
}): boolean {
  return !s.isSolo && !s.isSpectator && !s.isOver && !s.isSuspended && !s.votedPause
}
