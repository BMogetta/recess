import { create } from 'zustand'

export const QueueStatus = {
  Idle: 'idle',
  Queued: 'queued',
  MatchFound: 'match_found',
} as const
export type QueueStatus = (typeof QueueStatus)[keyof typeof QueueStatus]

interface QueueState {
  queueStatus: QueueStatus
  queueJoinedAt: number | null
  /** Server's estimated wait in seconds, or null when it has too few samples. */
  estimatedWaitSecs: number | null
  matchId: string | null

  /**
   * Enters the queue. Leaving estimatedWaitSecs out keeps the current one,
   * as when the server puts the player back after a proposal fell through.
   */
  setQueued: (joinedAt: number, estimatedWaitSecs?: number | null) => void
  /**
   * Applies the answer to the player's own join request. The matchmaker can
   * pair the player before that answer arrives, so a match_found already
   * received wins: overwriting it would hide the proposal until it expires.
   */
  setJoined: (joinedAt: number, estimatedWaitSecs: number | null) => void
  setMatchFound: (matchId: string) => void
  clearQueue: () => void
}

export const useQueueStore = create<QueueState>(set => ({
  queueStatus: QueueStatus.Idle,
  queueJoinedAt: null,
  estimatedWaitSecs: null,
  matchId: null,

  setQueued: (joinedAt, estimatedWaitSecs) =>
    set(state => ({
      queueStatus: QueueStatus.Queued,
      queueJoinedAt: joinedAt,
      estimatedWaitSecs:
        estimatedWaitSecs === undefined ? state.estimatedWaitSecs : estimatedWaitSecs,
      matchId: null,
    })),
  setJoined: (joinedAt, estimatedWaitSecs) =>
    set(state =>
      state.queueStatus === QueueStatus.MatchFound
        ? {}
        : {
            queueStatus: QueueStatus.Queued,
            queueJoinedAt: joinedAt,
            estimatedWaitSecs,
            matchId: null,
          },
    ),
  setMatchFound: matchId => set({ queueStatus: QueueStatus.MatchFound, matchId }),
  clearQueue: () =>
    set({
      queueStatus: QueueStatus.Idle,
      queueJoinedAt: null,
      estimatedWaitSecs: null,
      matchId: null,
    }),
}))
