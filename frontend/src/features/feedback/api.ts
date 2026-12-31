import { request, validatedRequest } from '@/lib/api'
import {
  type CreateFeedbackRequest,
  createFeedbackResponseSchema,
  type FeedbackStatus,
  listFeedbackResponseSchema,
} from '@/lib/schema-generated.zod'

/** Entries per admin list page (the server caps a page at 200). */
export const FEEDBACK_PAGE_SIZE = 50

export const feedback = {
  /** Sends feedback as the signed-in player (the server ties it to the caller). */
  send: (playerId: string, body: CreateFeedbackRequest) =>
    validatedRequest(createFeedbackResponseSchema, `/players/${playerId}/feedback`, {
      method: 'POST',
      body: JSON.stringify(body),
    }),

  // Admin (user-service, manager or owner)
  list: (status: FeedbackStatus | undefined, offset = 0, limit = FEEDBACK_PAGE_SIZE) => {
    const params = new URLSearchParams({ limit: String(limit), offset: String(offset) })
    if (status) params.set('status', status)
    return validatedRequest(listFeedbackResponseSchema, `/admin/feedback?${params}`)
  },
  setStatus: (id: string, status: FeedbackStatus) =>
    request<void>(`/admin/feedback/${encodeURIComponent(id)}/status`, {
      method: 'PUT',
      body: JSON.stringify({ status }),
    }),
  /** Same-origin URL of a screenshot; the session cookie authorizes it. */
  screenshotUrl: (id: string) => `/api/v1/admin/feedback/${encodeURIComponent(id)}/screenshot`,
}
