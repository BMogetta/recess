import { describe, expect, it } from 'vitest'
import type { RoomMessage } from '@/lib/schema-generated.zod'
import { appendRoomMessage, mergeRoomMessages } from '../roomMessages'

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
    expect(appendRoomMessage(undefined, msg('a', 1))).toEqual({ items: [msg('a', 1)], total: 1 })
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

  it('keeps only messages from the page end on when the page is cut short', () => {
    // The page holds the oldest 2 of 4; cached o is older and outside it.
    const fetched = { items: [msg('a', 1), msg('b', 2)], total: 4 }
    const cached = { items: [msg('o', 0), msg('c', 3)], total: 2 }
    expect(mergeRoomMessages(fetched, cached)).toEqual({
      items: [msg('a', 1), msg('b', 2), msg('c', 3)],
      total: 4,
    })
  })
})
