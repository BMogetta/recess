import type { GetRoomMessagesResponse, RoomMessage } from '@/lib/schema-generated.zod'

/** Adds a live message (WS event or POST response) unless it is already there. */
export function appendRoomMessage(
  prev: GetRoomMessagesResponse | undefined,
  msg: RoomMessage,
): GetRoomMessagesResponse {
  if (!prev) return { items: [msg], total: 1 }
  if (prev.items.some(m => m.message_id === msg.message_id)) return prev
  return { ...prev, items: [...prev.items, msg], total: prev.total + 1 }
}

/**
 * Merges a fetched history page into what the cache holds. A refetch can
 * read the database before a message is saved, then answer after that
 * message's WS event was appended: replacing the cache would drop it. So
 * cached messages the page lacks are kept, and the result is sorted by time
 * (a message's timestamp can be earlier than one that committed before it).
 * When the page is cut short by the limit, only cached messages from its
 * last one on are kept: older ones fall outside the page, not after it. The
 * page wins for every message it has (hidden flag, author avatar).
 */
export function mergeRoomMessages(
  fetched: GetRoomMessagesResponse,
  cached: GetRoomMessagesResponse | undefined,
): GetRoomMessagesResponse {
  if (!cached || cached.items.length === 0) return fetched
  const ids = new Set(fetched.items.map(m => m.message_id))
  const complete = fetched.items.length >= fetched.total
  const last = fetched.items[fetched.items.length - 1]
  const from = complete || !last ? Number.NEGATIVE_INFINITY : Date.parse(last.timestamp)
  const missing = cached.items.filter(
    m => !ids.has(m.message_id) && Date.parse(m.timestamp) >= from,
  )
  if (missing.length === 0) return fetched
  // Array.prototype.sort is stable, so equal timestamps keep page order first.
  const items = [...fetched.items, ...missing].sort(
    (a, b) => Date.parse(a.timestamp) - Date.parse(b.timestamp),
  )
  return { items, total: Math.max(fetched.total, items.length) }
}
