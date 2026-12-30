import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import type { GatewaySocket, WsEvent } from '@/lib/ws'
import { useRoomStore } from '@/stores/roomStore'
import { useSocketStore } from '@/stores/socketStore'

function fakeGateway() {
  const handlers = new Set<(e: WsEvent) => void>()
  return {
    url: 'ws://test/ws/players/p1',
    on: (h: (e: WsEvent) => void) => {
      handlers.add(h)
      return () => handlers.delete(h)
    },
    subscribeRoom: () => {},
    unsubscribeRoom: () => {},
    close: () => {},
    emit: (e: WsEvent) => {
      for (const h of handlers) h(e)
    },
  }
}

let gw: ReturnType<typeof fakeGateway>

beforeEach(() => {
  gw = fakeGateway()
  useSocketStore.setState({ gateway: gw as unknown as GatewaySocket })
  useRoomStore.setState({
    activeRoomId: 'room-1',
    roomSocketStatus: 'connected',
    roomAccessLost: null,
    isSpectator: true,
    spectatorCount: 3,
    presenceMap: { p2: true },
  })
})

afterEach(() => {
  useSocketStore.setState({ gateway: null })
})

describe('room_unsubscribed', () => {
  it('clears the active room and flags the lost access', () => {
    gw.emit({ type: 'room_unsubscribed', payload: { room_id: 'room-1' } })

    const s = useRoomStore.getState()
    expect(s.activeRoomId).toBeNull()
    expect(s.roomSocketStatus).toBe('disconnected')
    expect(s.isSpectator).toBe(false)
    expect(s.spectatorCount).toBe(0)
    expect(s.presenceMap).toEqual({})
    expect(s.roomAccessLost).toBe('room-1')
  })

  it('ignores an event for a room this tab is not in', () => {
    gw.emit({ type: 'room_unsubscribed', payload: { room_id: 'room-other' } })

    const s = useRoomStore.getState()
    expect(s.activeRoomId).toBe('room-1')
    expect(s.roomAccessLost).toBeNull()
  })

  it('flags 429 handshakes as too many tabs', () => {
    gw.emit({ type: 'ws_too_many_tabs', payload: null })
    expect(useRoomStore.getState().roomSocketStatus).toBe('too_many_tabs')
  })
})
