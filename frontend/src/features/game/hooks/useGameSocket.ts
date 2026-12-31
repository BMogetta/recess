import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect } from 'react'
import { GAME_SOUNDS } from '@/games/registry'
import { ResultStatus } from '@/lib/api'
import { keys } from '@/lib/queryClient'
import { playSound } from '@/lib/sfx'
import { notifyTurn } from '@/lib/turn-notifier'
import type { GatewaySocket, WsPayloadMoveResult } from '@/lib/ws'
import { useAppStore } from '@/stores/store'
import type { SessionCache } from '../api/session-cache'
import {
  asSimultaneousCommit,
  asSimultaneousPhase,
  keepOwnMove,
  mergeCommit,
} from '../simultaneous-phase'
import { asTeamResult, type TeamResult } from '../team-result'
import type { PauseResumeState } from './usePauseResume'
import type { RematchState } from './useRematch'

interface UseGameSocketOptions {
  sessionId: string
  gateway: GatewaySocket | null
  pauseResume: Pick<
    PauseResumeState,
    'setPauseVoteUpdate' | 'setResumeVoteUpdate' | 'onSessionSuspended' | 'onSessionResumed'
  >
  rematch: Pick<RematchState, 'onRematchVote' | 'onRematchReady' | 'onRematchGameStarted'>
  onGameOver: (
    winnerId: string | null,
    isDraw: boolean,
    team: TeamResult | null,
    loserId?: string | null,
  ) => void
  /** The room was closed under the session (admin force-close). */
  onRoomClosed?: (endedBy: string | null) => void
}

/**
 * Subscribes to the gateway WebSocket events for the active game session.
 *
 * Responsibilities:
 * - Handles move_applied and game_over events, and simultaneous_commit
 *   (who committed in a simultaneous phase) for the cached phase.
 * - Deduplicates WS updates against the React Query cache by checking move_count
 *   — prevents applying stale or out-of-order events.
 * - Delegates pause/resume and rematch event handling to the respective hooks
 *   via the pauseResume and rematch callbacks.
 * - Invalidates the session query on ws_connected to recover from reconnections.
 *
 * Separation of concerns:
 * - This hook does NOT own any state — it only reads from the socket and writes
 *   to the React Query cache or calls provided callbacks.
 * - All state mutations go through the callbacks passed in (pauseResume, rematch,
 *   onGameOver).
 *
 * @testability
 * Pass a mock socket object with a spy `.on()` method.
 * Trigger events by calling the listener captured from the spy.
 * Assert that queryClient cache is updated and callbacks are called.
 */
export function useGameSocket({
  sessionId,
  gateway,
  pauseResume,
  rematch,
  onGameOver,
  onRoomClosed,
}: UseGameSocketOptions): void {
  const qc = useQueryClient()

  const handleMovePayload = useCallback(
    (payload: WsPayloadMoveResult, type: 'move_applied' | 'game_over'): void => {
      // Player-channel events reach every screen of the player: a game they
      // surrendered and left can still be running while they play this one.
      if (payload.session?.id && payload.session.id !== sessionId) return

      const current = qc.getQueryData<SessionCache>(keys.session(sessionId))

      // Deduplicate move_applied events — ignore if older than or equal to cached.
      // Never deduplicate game_over — timeouts can end a game without changing move_count.
      if (
        type === 'move_applied' &&
        current?.session?.move_count !== undefined &&
        payload.session.move_count <= current.session.move_count
      ) {
        return
      }

      if (type === 'move_applied') {
        const localId = useAppStore.getState().player?.id
        const phase = keepOwnMove(current?.phase, asSimultaneousPhase(payload.phase), localId)
        qc.setQueryData(keys.session(sessionId), {
          session: payload.session,
          state: payload.state,
          phase,
          is_over: false,
        })
        // Notify if it's now the local player's turn (or they owe a move in
        // a simultaneous phase) and the tab is hidden.
        if (
          localId &&
          (payload.state.current_player_id === localId || phase?.pending.includes(localId))
        ) {
          notifyTurn()
          playSound(GAME_SOUNDS[payload.session.game_id], 'my_turn')
        }
      } else {
        qc.setQueryData(keys.session(sessionId), {
          session: payload.session,
          state: payload.state,
          is_over: true,
          result: payload.result
            ? {
                winner_id: payload.result.winner_id,
                loser_id: payload.result.loser_id,
                is_draw: payload.result.status === ResultStatus.Draw,
                team: asTeamResult(payload.result.team),
              }
            : null,
        })
        onGameOver(
          payload.result?.winner_id ?? null,
          payload.result?.status === ResultStatus.Draw,
          asTeamResult(payload.result?.team),
          payload.result?.loser_id ?? null,
        )
      }
    },
    [sessionId, qc, onGameOver],
  )

  // Gateway socket — handles all game events for the current session.
  useEffect((): (() => void) | undefined => {
    if (!gateway) return

    const off = gateway.on(event => {
      // Refetch on reconnect, and again once the room subscription is back:
      // an event published between the two reached neither path.
      if (event.type === 'ws_connected' || event.type === 'room_subscribed') {
        qc.invalidateQueries({ queryKey: keys.session(sessionId) })
      }
      if (event.type === 'move_applied') {
        handleMovePayload(event.payload, 'move_applied')
      }
      if (event.type === 'game_over') {
        handleMovePayload(event.payload, 'game_over')
      }
      if (event.type === 'simultaneous_commit') {
        // Someone committed in the phase under way: only who, never what.
        const commit = asSimultaneousCommit(event.payload)
        if (commit && commit.session_id === sessionId) {
          qc.setQueryData<SessionCache>(keys.session(sessionId), current =>
            current && current.session.move_count === commit.phase.phase_id
              ? { ...current, phase: mergeCommit(current.phase, commit.phase) }
              : current,
          )
        }
      }
      if (event.type === 'rematch_vote') {
        rematch.onRematchVote(event.payload.votes, event.payload.total_players)
      }
      if (event.type === 'rematch_ready') {
        rematch.onRematchReady(event.payload.room_id)
      }
      if (event.type === 'game_started') {
        rematch.onRematchGameStarted(event.payload.session.id)
      }
      if (event.type === 'pause_vote_update') {
        pauseResume.setPauseVoteUpdate(event.payload.votes ?? [], event.payload.required ?? 0)
      }
      if (event.type === 'session_suspended') {
        pauseResume.onSessionSuspended()
      }
      if (event.type === 'resume_vote_update') {
        pauseResume.setResumeVoteUpdate(event.payload.votes ?? [], event.payload.required ?? 0)
      }
      if (event.type === 'session_resumed') {
        pauseResume.onSessionResumed()
      }
      if (event.type === 'room_closed') {
        onRoomClosed?.(event.payload?.ended_by ?? null)
      }
    })

    return () => off()
  }, [
    gateway,
    sessionId,
    handleMovePayload,
    onRoomClosed,
    pauseResume.onSessionResumed,
    pauseResume.onSessionSuspended,
    pauseResume.setPauseVoteUpdate,
    pauseResume.setResumeVoteUpdate,
    qc.invalidateQueries,
    qc.setQueryData,
    rematch.onRematchGameStarted,
    rematch.onRematchReady,
    rematch.onRematchVote,
  ])
}
