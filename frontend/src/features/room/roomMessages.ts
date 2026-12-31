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
 * Merges a fetched history page (the newest page, or an older one read with
 * `before`) into what the cache holds. A refetch can read the database
 * before a message is saved, then answer after that message's WS event was
 * appended: replacing the cache would drop it. Older pages loaded earlier
 * must survive the next refetch of the newest page too. So cached messages
 * the page lacks are kept, and the result is sorted by time (a message's
 * timestamp can be earlier than one that committed before it). The page
 * wins for every message it has (hidden flag, author avatar).
 *
 * `has_more` describes the oldest message held: the cache's flag when it
 * holds messages older than the page, the page's otherwise.
 */
export function mergeRoomMessages(
  fetched: GetRoomMessagesResponse,
  cached: GetRoomMessagesResponse | undefined,
): GetRoomMessagesResponse {
  if (!cached || cached.items.length === 0) return fetched
  const ids = new Set(fetched.items.map(m => m.message_id))
  const missing = cached.items.filter(m => !ids.has(m.message_id))
  if (missing.length === 0) return fetched
  const first = fetched.items[0]
  const firstAt = first ? Date.parse(first.timestamp) : Number.NEGATIVE_INFINITY
  const holdsOlder = missing.some(m => Date.parse(m.timestamp) < firstAt)
  // Array.prototype.sort is stable, so equal timestamps keep page order first.
  const items = [...fetched.items, ...missing].sort(
    (a, b) => Date.parse(a.timestamp) - Date.parse(b.timestamp),
  )
  return {
    items,
    total: Math.max(fetched.total, items.length),
    has_more: holdsOlder ? cached.has_more : fetched.has_more,
  }
}
