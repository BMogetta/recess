import { mergeNewestPage, prependOlderPage } from '@/lib/chatHistory'
import type { GetRoomMessagesResponse, RoomMessage } from '@/lib/schema-generated.zod'

/** Adds a live message (WS event or POST response) unless it is already there. */
export function appendRoomMessage(
  prev: GetRoomMessagesResponse | undefined,
  msg: RoomMessage,
): GetRoomMessagesResponse {
  if (!prev) return { items: [msg], total: 1, has_more: false }
  if (prev.items.some(m => m.message_id === msg.message_id)) return prev
  return { ...prev, items: [...prev.items, msg], total: prev.total + 1 }
}

/**
 * Merges a fetch of the newest history page into what the cache holds
 * (rules in `mergeNewestPage`), keeping `total` at least the number of
 * messages held.
 */
export function mergeRoomMessages(
  fetched: GetRoomMessagesResponse,
  cached: GetRoomMessagesResponse | undefined,
): GetRoomMessagesResponse {
  const merged = mergeNewestPage(fetched, cached)
  if (merged === fetched) return fetched
  return {
    items: merged.items,
    total: Math.max(fetched.total, merged.items.length),
    has_more: merged.has_more,
  }
}

/** Adds an older page to the cache (rules in `prependOlderPage`). */
export function prependEarlierPage(
  page: GetRoomMessagesResponse,
  cached: GetRoomMessagesResponse | undefined,
): GetRoomMessagesResponse {
  if (!cached) return page
  const { items } = prependOlderPage(page, cached)
  return {
    items,
    total: Math.max(page.total, cached.total, items.length),
    has_more: page.has_more,
  }
}
