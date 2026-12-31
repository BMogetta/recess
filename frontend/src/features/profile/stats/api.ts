import { validatedRequest } from '@/lib/api'
import {
  getRatingHistoryResponseSchema,
  listPlayerGameStatsResponseSchema,
} from '@/lib/schema-generated.zod'

/** Points the profile chart shows (the newest rated games). */
export const RATING_HISTORY_LIMIT = 50

export const playerStatsApi = {
  /** Per game stats, served by game-server (owner of the results). */
  games: (playerId: string) =>
    validatedRequest(
      listPlayerGameStatsResponseSchema,
      `/players/${encodeURIComponent(playerId)}/stats/games`,
    ),
  /** Display rating history, served by rating-service. */
  ratingHistory: (playerId: string, gameId: string) =>
    validatedRequest(
      getRatingHistoryResponseSchema,
      `/players/${encodeURIComponent(playerId)}/ratings/${encodeURIComponent(gameId)}/history?limit=${RATING_HISTORY_LIMIT}`,
    ),
}

export const statsKeys = {
  games: (playerId: string) => ['players', playerId, 'stats', 'games'] as const,
  ratingHistory: (playerId: string, gameId: string) =>
    ['players', playerId, 'ratings', gameId, 'history'] as const,
}
