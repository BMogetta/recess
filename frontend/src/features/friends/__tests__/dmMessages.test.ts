import { describe, expect, it } from 'vitest'
import type { DirectMessage } from '@/lib/schema-generated.zod'
import { mergeDmHistory, prependEarlierDms, toDmHistory } from '../dmMessages'

function msg(id: string, second: number, overrides?: Partial<DirectMessage>): DirectMessage {
  return {
    message_id: id,
    sender_id: 'p-ada',
    receiver_id: 'p-me',
    content: id,
    reported: false,
    hidden: false,
    timestamp: new Date(Date.UTC(2026, 0, 1, 0, 0, second)).toISOString(),
    ...overrides,
  }
}

describe('toDmHistory', () => {
  it('takes a full page to have more behind it', () => {
    expect(toDmHistory([msg('a', 1), msg('b', 2)], 2).has_more).toBe(true)
    expect(toDmHistory([msg('a', 1)], 2).has_more).toBe(false)
    expect(toDmHistory([], 2).has_more).toBe(false)
  })
})

describe('mergeDmHistory', () => {
  it('returns the fetched page when nothing is cached', () => {
    const fetched = toDmHistory([msg('a', 1)])
    expect(mergeDmHistory(fetched, undefined)).toBe(fetched)
  })

  it('keeps older pages that join the refetched newest page', () => {
    // Cache: an older page (a, b) loaded earlier plus the newest page (c, d).
    const cached = { items: [msg('a', 1), msg('b', 2), msg('c', 3), msg('d', 4)], has_more: false }
    // A refetch brings a new message and still overlaps the cache at c.
    const fetched = toDmHistory([msg('c', 3), msg('d', 4), msg('e', 5)], 3)
    expect(mergeDmHistory(fetched, cached)).toEqual({
      items: [msg('a', 1), msg('b', 2), msg('c', 3), msg('d', 4), msg('e', 5)],
      has_more: false,
    })
  })

  it('lets the refetch win for messages it has', () => {
    const cached = { items: [msg('a', 1), msg('b', 2)], has_more: false }
    const read = msg('b', 2, { read_at: '2026-01-01T00:01:00Z' })
    const fetched = toDmHistory([read], 1)
    expect(mergeDmHistory(fetched, cached).items).toEqual([msg('a', 1), read])
  })

  it('drops older pages when more than a page arrived since', () => {
    const cached = { items: [msg('a', 1), msg('b', 2)], has_more: false }
    // A full newest page that does not reach back to anything cached.
    const fetched = toDmHistory([msg('x', 10), msg('y', 11)], 2)
    expect(mergeDmHistory(fetched, cached)).toBe(fetched)
  })
})

describe('prependEarlierDms', () => {
  it('puts the older page before the cache and takes its has_more', () => {
    const cached = { items: [msg('c', 3), msg('d', 4)], has_more: true }
    const page = toDmHistory([msg('a', 1), msg('b', 2)], 50)
    expect(prependEarlierDms(page, cached)).toEqual({
      items: [msg('a', 1), msg('b', 2), msg('c', 3), msg('d', 4)],
      has_more: false,
    })
  })
})
