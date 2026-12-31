import { request, validatedRequest } from '@/lib/api'
import {
  type CreateFeedbackRequest,
  createFeedbackResponseSchema,
  type FeedbackStatus,
  listFeedbackResponseSchema,
} from '@/lib/schema-generated.zod'

export const feedback = {
  /** Sends feedback as the signed-in player (the server ties it to the caller). */
  send: (playerId: string, body: CreateFeedbackRequest) =>
    validatedRequest(createFeedbackResponseSchema, `/players/${playerId}/feedback`, {
      method: 'POST',
      body: JSON.stringify(body),
    }),

  // Admin (user-service, manager or owner)
  list: (status?: FeedbackStatus) =>
    validatedRequest(
      listFeedbackResponseSchema,
      `/admin/feedback${status ? `?status=${encodeURIComponent(status)}` : ''}`,
    ),
  setStatus: (id: string, status: FeedbackStatus) =>
    request<void>(`/admin/feedback/${encodeURIComponent(id)}/status`, {
      method: 'PUT',
      body: JSON.stringify({ status }),
    }),
  /** Same-origin URL of a screenshot; the session cookie authorizes it. */
  screenshotUrl: (id: string) => `/api/v1/admin/feedback/${encodeURIComponent(id)}/screenshot`,
}
