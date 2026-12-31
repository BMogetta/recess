import { mergeNewestPage, prependOlderPage } from '@/lib/chatHistory'
import type { DirectMessage } from '@/lib/schema-generated.zod'

/** Messages per DM history request. */
export const DM_PAGE_SIZE = 50

/** The cached DM conversation: the messages loaded so far, oldest first. */
export interface DmHistory {
  items: DirectMessage[]
  /** Older messages may exist before `items[0]`. */
  has_more: boolean
}

/**
 * Wraps one DM history response. The endpoint answers a bare array, so a
 * full page is taken to have more behind it; when it was exactly the oldest
 * page, loading earlier answers an empty page and ends there.
 */
export function toDmHistory(items: DirectMessage[], limit = DM_PAGE_SIZE): DmHistory {
  return { items, has_more: items.length >= limit }
}

/**
 * Merges a refetch of the newest page into the cache, keeping older pages
 * loaded with "load earlier" while they still join it (`mergeNewestPage`).
 */
export function mergeDmHistory(fetched: DmHistory, cached: DmHistory | undefined): DmHistory {
  const merged = mergeNewestPage(fetched, cached)
  if (merged === fetched) return fetched
  return { items: merged.items, has_more: merged.has_more ?? false }
}

/** Adds an older page (read with `before` set to the oldest cached message). */
export function prependEarlierDms(page: DmHistory, cached: DmHistory | undefined): DmHistory {
  const merged = prependOlderPage(page, cached)
  return { items: merged.items, has_more: page.has_more }
}
