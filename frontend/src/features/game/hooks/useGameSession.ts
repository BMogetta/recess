import { useQuery } from '@tanstack/react-query'
import { useEffect, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { rooms } from '@/features/room/api'
import type { GameData } from '@/games/registry'
import { keys } from '@/lib/queryClient'
import type { GameSession, SimultaneousPhase } from '@/lib/schema-generated.zod'
import type { AvatarSpec } from '@/ui/avatar'
import { withBotDisplayNames } from '@/utils/botNames'
import { gameSessionQuery } from '../session-load-error'
import { asSimultaneousPhase } from '../simultaneous-phase'
import { asTeamResult, type TeamResult } from '../team-result'

interface UseGameSessionOptions {
  sessionId: string
  onGameOver: (
    winnerId: string | null,
    isDraw: boolean,
    team: TeamResult | null,
    loserId?: string | null,
  ) => void
}

interface UseGameSessionReturn {
  session: GameSession | null
  gameData: GameData | null
  /** The simultaneous phase the session is in, or null outside one. */
  phase: SimultaneousPhase | null
  roomPlayers: {
    id: string
    username: string
    is_bot: boolean
    bot_profile?: 'easy' | 'medium' | 'hard' | 'aggressive'
    /** From the room view; null when it carried none (user-service down). */
    avatar: AvatarSpec | null
  }[]
  loadError: Error | null
  /** Refetches the session after a failed load. */
  retryLoad: () => void
  /** The session request is in flight (first load or a retry). */
  isFetching: boolean
}

/**
 * Manages fetching and syncing game session state.
 *
 * Responsibilities:
 * - Fetches the session once on mount. WS events (move_applied, game_over)
 *   keep the cache in sync — no polling needed.
 * - On WS reconnect, useGameSocket invalidates the session query to resync.
 * - Fetches room players (stale forever — they don't change mid-game) and
 *   gives bots their display name.
 * - Calls onGameOver when the session's finished_at is set on initial load
 *   (covers the "player returns to an already-finished game" case).
 *
 * @testability
 * Mock `sessions.get` and `rooms.get` from `../../lib/api`.
 * Pass a spy as `onGameOver` to assert it's called with the right arguments.
 */
export function useGameSession({
  sessionId,
  onGameOver,
}: UseGameSessionOptions): UseGameSessionReturn {
  const { data, error: loadError, refetch, isFetching } = useQuery(gameSessionQuery(sessionId))

  const session = data?.session ?? null
  const gameData = (data?.state as GameData) ?? null
  const phase = asSimultaneousPhase(data?.phase)

  useEffect(() => {
    if (!data?.session?.finished_at) return
    // Guard: if result is absent, the WS game_over event already called
    // onGameOver with the correct winner. Do not overwrite it with null.
    if (!data?.result) return
    onGameOver(
      data.result.winner_id ?? null,
      data.result.is_draw ?? false,
      asTeamResult(data.result.team),
      data.result.loser_id ?? null,
    )
  }, [data?.session?.finished_at, data?.result?.winner_id, data?.result, onGameOver])

  const { data: roomData } = useQuery({
    queryKey: keys.room(session?.room_id ?? ''),
    queryFn: () => rooms.get(session!.room_id),
    enabled: !!session?.room_id,
    staleTime: Infinity,
  })

  // Renderers show `username`; bots get their display name ("Bot Hard #2")
  // there, while the id stays the identity.
  const { t } = useTranslation()
  const roomPlayers = useMemo(
    () =>
      withBotDisplayNames(roomData?.players ?? [], t).map(p => ({
        id: p.id,
        username: p.username,
        is_bot: p.is_bot,
        bot_profile: p.bot_profile,
        avatar: p.avatar ?? null,
      })),
    [roomData?.players, t],
  )

  return {
    session,
    gameData,
    phase,
    roomPlayers,
    loadError: loadError as Error | null,
    retryLoad: () => {
      refetch()
    },
    isFetching,
  }
}
