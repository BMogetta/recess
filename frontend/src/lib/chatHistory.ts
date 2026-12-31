/**
 * Merge rules for chat histories that load their newest page and page back
 * with a `before` cursor (room chat and direct messages, see "Chat history
 * pages" in shared/contracts.md).
 */

/** The fields of a chat message the history order depends on. */
export interface HistoryMessage {
  message_id: string
  timestamp: string
}

/** A run of consecutive messages, oldest first. */
export interface HistoryPage<T extends HistoryMessage> {
  items: T[]
  /** Older messages exist before `items[0]`. */
  has_more?: boolean
}

/** Server order: timestamp, then message id (uuids compare like their hex text). */
export function byServerOrder(a: HistoryMessage, b: HistoryMessage): number {
  const dt = Date.parse(a.timestamp) - Date.parse(b.timestamp)
  if (dt !== 0) return dt
  return a.message_id < b.message_id ? -1 : a.message_id > b.message_id ? 1 : 0
}

/**
 * Merges a fetch of the newest history page into what the cache holds, and
 * returns `fetched` itself when the cache adds nothing. A refetch can read
 * the database before a message is saved, then answer after that message
 * was added live: replacing the cache would drop it. So cached messages the
 * page lacks are kept and the result is sorted (a message's timestamp can be
 * earlier than one that committed before it). The page wins for every
 * message it has (hidden flag, read state, author avatar).
 *
 * Cached messages older than the page (loaded earlier) are kept only when
 * they join it: the page is the whole history, or its oldest message was
 * already cached. Otherwise more than a page arrived while the history was
 * not refreshed, and keeping them would hide the messages in between; they
 * are dropped and paging back starts again from the page.
 */
export function mergeNewestPage<T extends HistoryMessage>(
  fetched: HistoryPage<T>,
  cached: HistoryPage<T> | undefined,
): HistoryPage<T> {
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
  return {
    items: [...fetched.items, ...missing].sort(byServerOrder),
    has_more: holdsOlder ? cached.has_more : fetched.has_more,
  }
}

/**
 * Adds an older page (read with `before` set to the oldest cached message)
 * to the cache. The page ends right before the cache starts, so `has_more`
 * is the page's.
 */
export function prependOlderPage<T extends HistoryMessage>(
  page: HistoryPage<T>,
  cached: HistoryPage<T> | undefined,
): HistoryPage<T> {
  if (!cached) return page
  const ids = new Set(cached.items.map(m => m.message_id))
  return {
    items: [...page.items.filter(m => !ids.has(m.message_id)), ...cached.items].sort(byServerOrder),
    has_more: page.has_more,
  }
}
