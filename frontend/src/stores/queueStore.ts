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
   * Bumped by every queue state change. A join request reads it when it is
   * sent, and its answer applies only if nothing changed in between.
   */
  queueEpoch: number

  /**
   * Enters the queue. Leaving estimatedWaitSecs out keeps the current one,
   * as when the server puts the player back after a proposal fell through.
   */
  setQueued: (joinedAt: number, estimatedWaitSecs?: number | null) => void
  /**
   * Applies the answer to the player's own join request, sent at
   * `requestEpoch`. The matchmaker can pair the player (and the game can even
   * start) before that answer arrives; a queue event received since then is
   * newer, so the answer is dropped instead of hiding a proposal behind a
   * "searching" panel until it expires.
   */
  setJoined: (requestEpoch: number, joinedAt: number, estimatedWaitSecs: number | null) => void
  setMatchFound: (matchId: string) => void
  clearQueue: () => void
}

export const useQueueStore = create<QueueState>(set => ({
  queueStatus: QueueStatus.Idle,
  queueJoinedAt: null,
  estimatedWaitSecs: null,
  matchId: null,
  queueEpoch: 0,

  setQueued: (joinedAt, estimatedWaitSecs) =>
    set(state => ({
      queueEpoch: state.queueEpoch + 1,
      queueStatus: QueueStatus.Queued,
      queueJoinedAt: joinedAt,
      estimatedWaitSecs:
        estimatedWaitSecs === undefined ? state.estimatedWaitSecs : estimatedWaitSecs,
      matchId: null,
    })),
  setJoined: (requestEpoch, joinedAt, estimatedWaitSecs) =>
    set(state =>
      state.queueEpoch !== requestEpoch
        ? {}
        : {
            queueEpoch: state.queueEpoch + 1,
            queueStatus: QueueStatus.Queued,
            queueJoinedAt: joinedAt,
            estimatedWaitSecs,
            matchId: null,
          },
    ),
  setMatchFound: matchId =>
    set(state => ({
      queueEpoch: state.queueEpoch + 1,
      queueStatus: QueueStatus.MatchFound,
      matchId,
    })),
  clearQueue: () =>
    set(state => ({
      queueEpoch: state.queueEpoch + 1,
      queueStatus: QueueStatus.Idle,
      queueJoinedAt: null,
      estimatedWaitSecs: null,
      matchId: null,
    })),
}))
