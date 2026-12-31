import { describe, expect, it } from 'vitest'
import type { RoomMessage } from '@/lib/schema-generated.zod'
import { appendRoomMessage, mergeRoomMessages, prependEarlierPage } from '../roomMessages'

function msg(id: string, second: number, overrides?: Partial<RoomMessage>): RoomMessage {
  return {
    message_id: id,
    room_id: 'room-1',
    player_id: 'p1',
    content: id,
    reported: false,
    hidden: false,
    timestamp: new Date(Date.UTC(2026, 0, 1, 0, 0, second)).toISOString(),
    ...overrides,
  }
}

describe('appendRoomMessage', () => {
  it('starts a list when the cache is empty', () => {
    expect(appendRoomMessage(undefined, msg('a', 1))).toEqual({
      items: [msg('a', 1)],
      total: 1,
      has_more: false,
    })
  })

  it('ignores a message already listed', () => {
    const prev = { items: [msg('a', 1)], total: 1 }
    expect(appendRoomMessage(prev, msg('a', 1))).toBe(prev)
  })
})

describe('mergeRoomMessages', () => {
  it('returns the fetched page when nothing is cached', () => {
    const fetched = { items: [msg('a', 1)], total: 1 }
    expect(mergeRoomMessages(fetched, undefined)).toBe(fetched)
    expect(mergeRoomMessages(fetched, { items: [], total: 0 })).toBe(fetched)
  })

  it('keeps a live message that arrived after the page was read', () => {
    const fetched = { items: [msg('a', 1)], total: 1 }
    const cached = { items: [msg('a', 1), msg('b', 2)], total: 2 }
    expect(mergeRoomMessages(fetched, cached)).toEqual({
      items: [msg('a', 1), msg('b', 2)],
      total: 2,
    })
  })

  it('keeps a live message when the page is empty', () => {
    const fetched = { items: [], total: 0 }
    const cached = { items: [msg('b', 2)], total: 1 }
    expect(mergeRoomMessages(fetched, cached).items).toEqual([msg('b', 2)])
  })

  it('takes the page version of a message it has', () => {
    const fetched = { items: [msg('a', 1, { hidden: true })], total: 1 }
    const cached = { items: [msg('a', 1)], total: 1 }
    expect(mergeRoomMessages(fetched, cached)).toBe(fetched)
  })

  it('keeps and orders a live message timestamped before the page end when the page is complete', () => {
    // a got the earlier timestamp but committed after b, so the page missed it.
    const fetched = { items: [msg('b', 2)], total: 1 }
    const cached = { items: [msg('b', 2), msg('a', 1)], total: 2 }
    expect(mergeRoomMessages(fetched, cached)).toEqual({
      items: [msg('a', 1), msg('b', 2)],
      total: 2,
    })
  })

  it('keeps older messages loaded earlier when the newest page is refetched', () => {
    // The newest page holds b..c; a came from an older page.
    const fetched = { items: [msg('b', 2), msg('c', 3)], total: 3, has_more: true }
    const cached = { items: [msg('a', 1), msg('b', 2)], total: 3, has_more: false }
    expect(mergeRoomMessages(fetched, cached)).toEqual({
      items: [msg('a', 1), msg('b', 2), msg('c', 3)],
      total: 3,
      has_more: false,
    })
  })

  it('drops older cached messages that do not join a newest page with more before it', () => {
    // More than a page arrived while the chat was not listening: keeping a
    // would hide the messages between a and c.
    const fetched = { items: [msg('c', 3), msg('d', 4)], total: 9, has_more: true }
    const cached = { items: [msg('a', 1), msg('e', 5)], total: 2, has_more: false }
    expect(mergeRoomMessages(fetched, cached)).toEqual({
      items: [msg('c', 3), msg('d', 4), msg('e', 5)],
      total: 9,
      has_more: true,
    })
  })

  it('orders equal timestamps by message id, like the server', () => {
    const fetched = { items: [msg('b', 1)], total: 2, has_more: false }
    const cached = { items: [msg('a', 1)], total: 1, has_more: false }
    expect(mergeRoomMessages(fetched, cached).items).toEqual([msg('a', 1), msg('b', 1)])
  })

  it('keeps the page has_more when the cache only adds newer live messages', () => {
    const fetched = { items: [msg('b', 2)], total: 5, has_more: true }
    const cached = { items: [msg('c', 3)], total: 1, has_more: false }
    expect(mergeRoomMessages(fetched, cached).has_more).toBe(true)
  })
})

describe('prependEarlierPage', () => {
  it('puts the older page first and takes its has_more', () => {
    const cached = { items: [msg('b', 2), msg('c', 3)], total: 3, has_more: true }
    expect(prependEarlierPage({ items: [msg('a', 1)], total: 3, has_more: true }, cached)).toEqual({
      items: [msg('a', 1), msg('b', 2), msg('c', 3)],
      total: 3,
      has_more: true,
    })
    expect(
      prependEarlierPage({ items: [msg('a', 1)], total: 3, has_more: false }, cached).has_more,
    ).toBe(false)
  })
})
