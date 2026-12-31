import { validatedRequest } from '@/lib/api'
import { getRatingHistoryResponseSchema } from '@/lib/schema-generated.zod'

export const ratings = {
  /** The player's display rating after each of their last `limit` rated games. */
  history: (playerId: string, gameId: string, limit: number) =>
    validatedRequest(
      getRatingHistoryResponseSchema,
      `/players/${playerId}/ratings/${gameId}/history?limit=${limit}`,
    ),
}
