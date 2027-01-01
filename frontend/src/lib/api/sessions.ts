import { z } from '@/lib/zod'
import { request, validatedRequest, withIdempotencyKey } from '../api'
import type {
  ApplyMoveRequest,
  QuickReactionKind,
  SendReactionRequest,
} from '../schema-generated.zod'
import {
  applyMoveResponseSchema,
  getSessionResponseSchema,
  moveSchema,
  pauseVoteResultSchema,
  readyVoteResultSchema,
  sendReactionResponseSchema,
  sessionEventSchema,
  voteRematchResponseSchema,
} from '../schema-generated.zod'

export const sessions = {
  get: (id: string) => validatedRequest(getSessionResponseSchema, `/sessions/${id}`),
  ready: (sessionId: string) =>
    validatedRequest(readyVoteResultSchema, `/sessions/${sessionId}/ready`, {
      method: 'POST',
      body: JSON.stringify({}),
    }),
  /**
   * Sends a move. In a simultaneous phase, phase is the phase_id the move
   * was made for: the server refuses it (409) once that phase is over.
   */
  move: (sessionId: string, payload: Record<string, unknown>, phase?: number) => {
    const body: ApplyMoveRequest = phase === undefined ? { payload } : { payload, phase }
    return validatedRequest(
      applyMoveResponseSchema,
      `/sessions/${sessionId}/move`,
      withIdempotencyKey({ method: 'POST', body: JSON.stringify(body) }),
    )
  },
  surrender: (sessionId: string) => {
    return validatedRequest(applyMoveResponseSchema, `/sessions/${sessionId}/surrender`, {
      method: 'POST',
      body: JSON.stringify({}),
    })
  },
  rematch: (sessionId: string) => {
    return validatedRequest(voteRematchResponseSchema, `/sessions/${sessionId}/rematch`, {
      method: 'POST',
      body: JSON.stringify({}),
    })
  },
  pause: (sessionId: string) => {
    return validatedRequest(pauseVoteResultSchema, `/sessions/${sessionId}/pause`, {
      method: 'POST',
      body: JSON.stringify({}),
    })
  },
  resume: (sessionId: string) => {
    return validatedRequest(pauseVoteResultSchema, `/sessions/${sessionId}/resume`, {
      method: 'POST',
      body: JSON.stringify({}),
    })
  },
  /** Sends a quick reaction to everyone at the table (seated players only). */
  react: (sessionId: string, reaction: QuickReactionKind) => {
    const body: SendReactionRequest = { reaction }
    return validatedRequest(sendReactionResponseSchema, `/sessions/${sessionId}/reactions`, {
      method: 'POST',
      body: JSON.stringify(body),
    })
  },
  // Manager only. Records an aborted, unrated result and broadcasts
  // room_closed to all clients. The reason is required.
  forceClose: (sessionId: string, reason: string) =>
    request<void>(`/sessions/${sessionId}`, { method: 'DELETE', body: JSON.stringify({ reason }) }),
  events: (id: string) => validatedRequest(z.array(sessionEventSchema), `/sessions/${id}/events`),
  history: (id: string) => validatedRequest(z.array(moveSchema), `/sessions/${id}/history`),

  // Debug-only: only registered on the server when ALLOW_DEBUG_SCENARIOS=true
  // (auto-true under TEST_MODE). Used by the dev ScenarioPicker.
  loadScenario: (sessionId: string, scenarioId: string) =>
    request<unknown>(`/sessions/${sessionId}/debug/load-scenario`, {
      method: 'POST',
      body: JSON.stringify({ scenario_id: scenarioId }),
    }),
}

export interface ScenarioSummary {
  id: string
  name: string
  description: string
}

export const scenarios = {
  list: (gameId: string) => request<ScenarioSummary[]>(`/games/${gameId}/scenarios`),
}
