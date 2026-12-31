import type { GameSession, SimultaneousPhase } from '@/lib/schema-generated.zod'
import type { TeamResult } from '../team-result'

/**
 * Unified cache shape for session queries written to the React Query cache
 * under keys.session(id).
 *
 * Both the HTTP response (SessionResponse) and WS-patched updates
 * (game_over, move_applied) share this structure. Using a single type
 * prevents shape mismatches between setQueryData calls and the
 * refetchInterval / useEffect reads in useGameSession.
 */
export interface SessionCache {
  session: GameSession
  state: unknown
  /**
   * The simultaneous phase the session is in (who owes a move, who
   * committed, the caller's own committed move), absent or null outside
   * one. The session response and move_applied carry it; a
   * simultaneous_commit event or the player's own accepted commit update it.
   */
  phase?: SimultaneousPhase | null
  result?: {
    winner_id?: string | null
    /** The one loser of a game with no single winner (every other player won). */
    loser_id?: string | null
    is_draw?: boolean
    /** Set only for cooperative games. */
    team?: TeamResult | null
  } | null
}
