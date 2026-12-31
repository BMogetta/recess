import { z } from 'zod'
import { request, validatedRequest, withIdempotencyKey } from '@/lib/api'
import type {
  AddBotRequest,
  CreateRoomRequest,
  JoinRoomRequest,
  ReportDmRequest,
  SendDmRequest,
  SendRoomMessageRequest,
  UpdateRoomSettingRequest,
} from '@/lib/schema-generated.zod'
import {
  addBotResponseSchema,
  botProfileSchema,
  createRoomResponseSchema,
  gameSessionSchema,
  getDmHistoryResponseSchema,
  getDmUnreadCountResponseSchema,
  getMutesResponseSchema,
  getRoomMessagesResponseSchema,
  getRoomResponseSchema,
  joinRoomResponseSchema,
  sendDmResponseSchema,
  sendRoomMessageResponseSchema,
} from '@/lib/schema-generated.zod'

// --- Rooms -------------------------------------------------------------------

// listRoomsResponseSchema can't resolve $ref to another response schema,
// so we compose it from getRoomResponseSchema (RoomView) inline.
const paginatedRoomsSchema = z.object({
  items: z.array(getRoomResponseSchema),
  total: z.number(),
})

export const rooms = {
  list: (limit = 20, offset = 0) =>
    validatedRequest(paginatedRoomsSchema, `/rooms?limit=${limit}&offset=${offset}`),
  get: (id: string) => validatedRequest(getRoomResponseSchema, `/rooms/${id}`),
  /** `solo` creates a one-seat solo room (only for games with `solo` in GET /games). */
  create: (gameId: string, _playerId: string, turnTimeoutSecs?: number, solo = false) => {
    const body: CreateRoomRequest = {
      game_id: gameId,
      ...(turnTimeoutSecs != null && { turn_timeout_secs: turnTimeoutSecs }),
      ...(solo && { solo: true }),
    }
    return validatedRequest(
      createRoomResponseSchema,
      '/rooms',
      withIdempotencyKey({ method: 'POST', body: JSON.stringify(body) }),
    )
  },
  join: (code: string) => {
    const body: JoinRoomRequest = { code }
    return validatedRequest(
      joinRoomResponseSchema,
      '/rooms/join',
      withIdempotencyKey({ method: 'POST', body: JSON.stringify(body) }),
    )
  },
  leave: (roomId: string) => {
    return request<void>(`/rooms/${roomId}/leave`, {
      method: 'POST',
      body: JSON.stringify({}),
    })
  },
  start: (roomId: string) => {
    return validatedRequest(gameSessionSchema, `/rooms/${roomId}/start`, {
      method: 'POST',
      body: JSON.stringify({}),
    })
  },
  updateSetting: (roomId: string, key: string, value: string) => {
    const body: UpdateRoomSettingRequest = { value }
    return request<void>(`/rooms/${roomId}/settings/${encodeURIComponent(key)}`, {
      method: 'PUT',
      body: JSON.stringify(body),
    })
  },
  /** Newest page of the room chat, oldest first; `before` pages back from a message id. */
  messages: (roomId: string, { before, limit = 50 }: { before?: string; limit?: number } = {}) => {
    const params = new URLSearchParams({ limit: String(limit) })
    if (before) params.set('before', before)
    return validatedRequest(getRoomMessagesResponseSchema, `/rooms/${roomId}/messages?${params}`)
  },
  /** Sends text, or a GIF the GIF search served (`{ gif_id }`). */
  sendMessage: (roomId: string, playerId: string, message: string | { gif_id: string }) => {
    const body: SendRoomMessageRequest =
      typeof message === 'string' ? { content: message } : { gif_id: message.gif_id }
    return validatedRequest(sendRoomMessageResponseSchema, `/rooms/${roomId}/messages`, {
      method: 'POST',
      body: JSON.stringify({ player_id: playerId, ...body }),
    })
  },
}

// --- Bots --------------------------------------------------------------------

export const bots = {
  profiles: () => validatedRequest(z.array(botProfileSchema), '/bots/profiles'),
  add: (roomId: string, _playerId: string, profile: string) => {
    const body: AddBotRequest = { profile: profile as AddBotRequest['profile'] }
    return validatedRequest(addBotResponseSchema, `/rooms/${roomId}/bots`, {
      method: 'POST',
      body: JSON.stringify(body),
    })
  },
  remove: (roomId: string, _playerId: string, botId: string) => {
    return request<void>(`/rooms/${roomId}/bots/${botId}`, {
      method: 'DELETE',
      body: JSON.stringify({}),
    })
  },
}

// --- Mutes -------------------------------------------------------------------

export const mutes = {
  mute: (playerId: string, mutedId: string) =>
    request<void>(`/players/${mutedId}/mute`, {
      method: 'POST',
      body: JSON.stringify({ player_id: playerId, muted_id: mutedId }),
    }),
  unmute: (playerId: string, mutedId: string) =>
    request<void>(`/players/${playerId}/mute/${mutedId}`, {
      method: 'DELETE',
      body: JSON.stringify({ player_id: playerId }),
    }),
  list: (playerId: string) =>
    validatedRequest(getMutesResponseSchema, `/players/${playerId}/mutes`),
}

// --- Direct messages ---------------------------------------------------------

export const dm = {
  /** Sends text, or a GIF the GIF search served (`{ gif_id }`). */
  send: (playerId: string, receiverId: string, message: string | { gif_id: string }) => {
    const body: SendDmRequest =
      typeof message === 'string' ? { content: message } : { gif_id: message.gif_id }
    return validatedRequest(
      sendDmResponseSchema,
      `/players/${receiverId}/dm`,
      withIdempotencyKey({
        method: 'POST',
        body: JSON.stringify({ player_id: playerId, ...body }),
      }),
    )
  },
  history: (
    playerA: string,
    playerB: string,
    { before, limit = 50 }: { before?: string; limit?: number } = {},
  ) => {
    const params = new URLSearchParams({ limit: String(limit) })
    if (before) params.set('before', before)
    return validatedRequest(
      getDmHistoryResponseSchema,
      `/players/${playerA}/dm/${playerB}?${params}`,
    )
  },
  unreadCount: (playerId: string) =>
    validatedRequest(getDmUnreadCountResponseSchema, `/players/${playerId}/dm/unread`),
  /** Marks every unread message from otherId to playerId read, past any history page. */
  markConversationRead: (playerId: string, otherId: string) =>
    request<void>(`/players/${playerId}/dm/${otherId}/read`, { method: 'POST' }),
  report: (callerId: string, playerA: string, playerB: string, messageId: string) => {
    const body: ReportDmRequest = { message_id: messageId }
    return request<void>(`/players/${playerA}/dm/${playerB}/report`, {
      method: 'POST',
      body: JSON.stringify({ player_id: callerId, ...body }),
    })
  },
}
