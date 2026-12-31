import { create } from 'zustand'
import type { GetQueueStatusResponse } from '@/lib/schema-generated.zod'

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
  /**
   * Applies the server's queue state, read at `requestEpoch` after the socket
   * (re)connects, so a match_found or queue event missed while offline is
   * recovered. Like setJoined, it is dropped if a queue event arrived since
   * the read was sent. A state the store already shows is left alone, and
   * `resolving` (proposal over, outcome event not sent yet) changes nothing.
   */
  syncStatus: (requestEpoch: number, status: GetQueueStatusResponse) => void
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
  syncStatus: (requestEpoch, status) =>
    set(state => {
      if (state.queueEpoch !== requestEpoch) return {}
      switch (status.status) {
        case QueueStatus.MatchFound:
          if (!status.match_id) return {}
          if (state.queueStatus === QueueStatus.MatchFound && state.matchId === status.match_id) {
            return {}
          }
          return {
            queueEpoch: state.queueEpoch + 1,
            queueStatus: QueueStatus.MatchFound,
            matchId: status.match_id,
          }
        case QueueStatus.Queued: {
          const parsed = status.joined_at ? Date.parse(status.joined_at) : Number.NaN
          // Capped at now: a server clock ahead of ours must not show a
          // negative wait.
          const joinedAt = Number.isNaN(parsed) ? Date.now() : Math.min(parsed, Date.now())
          // No epoch bump: the server says queued, so a join answer still in
          // flight agrees with it and must still apply its wait estimate.
          return { queueStatus: QueueStatus.Queued, queueJoinedAt: joinedAt, matchId: null }
        }
        case 'resolving':
          // The outcome event follows; keep what is shown until then.
          return {}
        default:
          if (state.queueStatus === QueueStatus.Idle) return {}
          return {
            queueEpoch: state.queueEpoch + 1,
            queueStatus: QueueStatus.Idle,
            queueJoinedAt: null,
            estimatedWaitSecs: null,
            matchId: null,
          }
      }
    }),
  clearQueue: () =>
    set(state => ({
      queueEpoch: state.queueEpoch + 1,
      queueStatus: QueueStatus.Idle,
      queueJoinedAt: null,
      estimatedWaitSecs: null,
      matchId: null,
    })),
}))
