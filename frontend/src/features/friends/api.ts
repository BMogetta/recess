import { request, validatedRequest, withIdempotencyKey } from '@/lib/api'
import {
  type DmConversation,
  type FriendshipView,
  listBlockedPlayersResponseSchema,
  listFriendGamesResponseSchema,
  type PlayerSearchResult,
} from '@/lib/schema-generated.zod'

// Re-export for convenience so consumers don't need to know the source.
// Preserve existing name casing used by consumers.
export type {
  DmConversation as DMConversation,
  FriendGame,
  FriendshipView,
  PlayerSearchResult,
} from '@/lib/schema-generated.zod'

// --- Player search -----------------------------------------------------------

export const players = {
  search: (username: string) =>
    request<PlayerSearchResult>(`/players/search?username=${encodeURIComponent(username)}`),
}

// --- Friends -----------------------------------------------------------------

export const friends = {
  list: (playerId: string) => request<FriendshipView[]>(`/players/${playerId}/friends`),

  pending: (playerId: string) => request<FriendshipView[]>(`/players/${playerId}/friends/pending`),

  sendRequest: (playerId: string, targetId: string) =>
    request<unknown>(
      `/players/${playerId}/friends/${targetId}`,
      withIdempotencyKey({ method: 'POST', body: JSON.stringify({}) }),
    ),

  acceptRequest: (playerId: string, requesterId: string) =>
    request<unknown>(`/players/${playerId}/friends/${requesterId}/accept`, {
      method: 'PUT',
      body: JSON.stringify({}),
    }),

  declineRequest: (playerId: string, requesterId: string) =>
    request<void>(`/players/${playerId}/friends/${requesterId}/decline`, {
      method: 'DELETE',
      body: JSON.stringify({}),
    }),

  remove: (playerId: string, friendId: string) =>
    request<void>(`/players/${playerId}/friends/${friendId}`, {
      method: 'DELETE',
      body: JSON.stringify({}),
    }),
}

// --- Friends' games -----------------------------------------------------------

export const friendGames = {
  /**
   * The live games of the caller's friends. Friends who hide their online
   * status are left out; room_id is only set when the caller may watch.
   */
  list: (playerId: string) =>
    validatedRequest(listFriendGamesResponseSchema, `/players/${playerId}/friend-games`),
}

// --- DM conversations --------------------------------------------------------

export const dmConversations = {
  list: (playerId: string) => request<DmConversation[]>(`/players/${playerId}/dm/conversations`),
}

// Re-export dm from room/api for convenience: DM send, history and read marking stay there.
export { dm } from '@/features/room/api'

// --- Blocks ------------------------------------------------------------------

export type { BlockedPlayer } from '@/lib/schema-generated.zod'

export const blocks = {
  /** The players the caller blocked, newest first. Only the owner may read it. */
  list: (playerId: string) =>
    validatedRequest(listBlockedPlayersResponseSchema, `/players/${playerId}/blocks`),

  block: (playerId: string, targetId: string) =>
    request<unknown>(`/players/${playerId}/block/${targetId}`, { method: 'POST' }),

  unblock: (playerId: string, targetId: string) =>
    request<void>(`/players/${playerId}/block/${targetId}`, { method: 'DELETE' }),
}

// --- Presence ----------------------------------------------------------------

export const presence = {
  check: (ids: string[]) => request<Record<string, boolean>>(`/presence?ids=${ids.join(',')}`),
}
