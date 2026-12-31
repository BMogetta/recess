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

// Server order: timestamp, then message id (uuids compare like their hex text).
function byServerOrder(a: RoomMessage, b: RoomMessage): number {
  const dt = Date.parse(a.timestamp) - Date.parse(b.timestamp)
  if (dt !== 0) return dt
  return a.message_id < b.message_id ? -1 : a.message_id > b.message_id ? 1 : 0
}

/**
 * Merges a fetch of the newest history page into what the cache holds. A
 * refetch can read the database before a message is saved, then answer
 * after that message's WS event was appended: replacing the cache would
 * drop it. So cached messages the page lacks are kept and the result is
 * sorted (a message's timestamp can be earlier than one that committed
 * before it). The page wins for every message it has (hidden flag, author
 * avatar).
 *
 * Cached messages older than the page (loaded earlier) are kept only when
 * they join it: the page is the whole history, or its oldest message was
 * already cached. Otherwise more than a page arrived while the chat was not
 * listening, and keeping them would hide the messages in between; they are
 * dropped and paging back starts again from the page.
 */
export function mergeRoomMessages(
  fetched: GetRoomMessagesResponse,
  cached: GetRoomMessagesResponse | undefined,
): GetRoomMessagesResponse {
  if (!cached || cached.items.length === 0) return fetched
  const ids = new Set(fetched.items.map(m => m.message_id))
  const first = fetched.items[0]
  const joins =
    !first || !fetched.has_more || cached.items.some(m => m.message_id === first.message_id)
  const missing = cached.items.filter(
    m => !ids.has(m.message_id) && (joins || !first || byServerOrder(m, first) > 0),
  )
  if (missing.length === 0) return fetched
  const holdsOlder = !!first && missing.some(m => byServerOrder(m, first) < 0)
  const items = [...fetched.items, ...missing].sort(byServerOrder)
  return {
    items,
    total: Math.max(fetched.total, items.length),
    has_more: holdsOlder ? cached.has_more : fetched.has_more,
  }
}

/**
 * Adds an older page (read with `before` set to the oldest cached message)
 * to the cache. The page ends right before the cache starts, so `has_more`
 * is the page's.
 */
export function prependEarlierPage(
  page: GetRoomMessagesResponse,
  cached: GetRoomMessagesResponse | undefined,
): GetRoomMessagesResponse {
  if (!cached) return page
  const ids = new Set(cached.items.map(m => m.message_id))
  const items = [...page.items.filter(m => !ids.has(m.message_id)), ...cached.items].sort(
    byServerOrder,
  )
  return {
    items,
    total: Math.max(page.total, cached.total, items.length),
    has_more: page.has_more,
  }
}
