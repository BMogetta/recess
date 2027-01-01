import { describe, expect, it } from 'vitest'
import type { RoomPlayer } from '@/lib/schema-generated.zod'
import { isSeated } from '../seated'

function seat(id: string, withdrawn?: boolean): RoomPlayer {
  return {
    id,
    username: id,
    role: 'player',
    is_bot: false,
    created_at: '2027-01-01T00:00:00Z',
    seat: 0,
    joined_at: '2027-01-01T00:00:00Z',
    ...(withdrawn !== undefined && { withdrawn }),
  }
}

describe('isSeated', () => {
  it('is true for a player in the room', () => {
    expect(isSeated({ players: [seat('a'), seat('b')] }, 'a')).toBe(true)
  })

  it('is false for a player not in the room', () => {
    expect(isSeated({ players: [seat('a')] }, 'c')).toBe(false)
  })

  it('is false for a player who withdrew from the running game', () => {
    expect(isSeated({ players: [seat('a', true), seat('b', false)] }, 'a')).toBe(false)
    expect(isSeated({ players: [seat('a', true), seat('b', false)] }, 'b')).toBe(true)
  })
})
