import { useMutation } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { ApiError } from '@/lib/api'
import { sessions } from '@/lib/api/sessions'
import { useToast } from '@/ui/Toast'
import { catchToAppError } from '@/utils/errors'

/**
 * game-server answers 409 with this error (and Retry-After) to a vote sent
 * while the session is still finishing, right after game_over. It clears
 * within moments, so the vote is retried instead of shown as an error.
 */
const REMATCH_NOT_READY = 'game is not finished yet'
const REMATCH_RETRIES = 3
const REMATCH_RETRY_DELAY_MS = 1000

function isRematchNotReady(e: unknown): boolean {
  return e instanceof ApiError && e.status === 409 && e.message === REMATCH_NOT_READY
}

/**
 * game-server answers the last vote with this 409 when the owner's Start won
 * the race to start the next game. The players get game_started from that
 * start, so it is not shown as an error.
 */
const GAME_ALREADY_STARTED = 'game already started'

function isGameAlreadyStarted(e: unknown): boolean {
  return e instanceof ApiError && e.status === 409 && e.message === GAME_ALREADY_STARTED
}

interface UseRematchOptions {
  sessionId: string
}

export interface RematchState {
  rematchVotes: number
  totalPlayers: number
  votedRematch: boolean
  isPending: boolean
  voteRematch: () => void
  /** Called by useGameSocket when rematch_vote WS event is received. */
  onRematchVote: (votes: number, total: number) => void
  /** Called by useGameSocket when rematch_ready WS event is received (fallback). */
  onRematchReady: (roomId: string) => void
  /** Called by useGameSocket when game_started is received during rematch. */
  onRematchGameStarted: (sessionId: string) => void
}

/**
 * Manages rematch voting state and navigation for a finished game session.
 *
 * Responsibilities:
 * - Tracks local voted state to prevent double-voting and update button UI.
 * - Navigates to the room when all players have voted (rematch_ready WS event).
 * - Exposes setters for useGameSocket to update vote counts from WS events.
 *
 * @testability
 * Mock `sessions.rematch` from `../../lib/api`.
 * Mock `useNavigate` from `@tanstack/react-router`.
 * Use renderHook to test that voteRematch calls the API and updates state.
 */
export function useRematch({ sessionId }: UseRematchOptions): RematchState {
  const toast = useToast()
  const navigate = useNavigate()

  const [rematchVotes, setRematchVotes] = useState(0)
  const [totalPlayers, setTotalPlayers] = useState(0)
  const [votedRematch, setVotedRematch] = useState(false)

  const mutation = useMutation({
    mutationFn: () => sessions.rematch(sessionId),
    retry: (failures, e) => failures < REMATCH_RETRIES && isRematchNotReady(e),
    retryDelay: REMATCH_RETRY_DELAY_MS,
    onSuccess: res => {
      setVotedRematch(true)
      setRematchVotes(res.votes)
      setTotalPlayers(res.total_players)
    },
    onError: e => {
      if (isGameAlreadyStarted(e)) return
      toast.showError(catchToAppError(e))
    },
  })

  return {
    rematchVotes,
    totalPlayers,
    votedRematch,
    isPending: mutation.isPending,
    voteRematch: () => mutation.mutate(),
    onRematchVote: (votes, total) => {
      setRematchVotes(votes)
      setTotalPlayers(total)
    },
    onRematchReady: (roomId: string) => {
      navigate({ to: '/rooms/$roomId', params: { roomId } })
    },
    onRematchGameStarted: (sessionId: string) => {
      navigate({ to: '/game/$sessionId', params: { sessionId } })
    },
  }
}
