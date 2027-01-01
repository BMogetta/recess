import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { NotificationPayloadFriendRequest } from '@/lib/api'
import { keys } from '@/lib/queryClient'
import { notificationSchema } from '@/lib/schema-generated.zod'
import type { GatewaySocket, WsEvent, WsPayloadNotificationReceived } from '@/lib/ws'
import { useSocketStore } from '@/stores/socketStore'
import { expectKnownKeys, type KeyList, wireEvent } from '@/test/wireFixtures'
import notificationWire from '../../../../../../services/notification-service/internal/consumer/testdata/ws/notification_received.json' with {
  type: 'json',
}
import { useNotificationEvents } from '../useNotificationEvents'

type Listener = (event: WsEvent) => void

function fakeGateway() {
  const listeners = new Set<Listener>()
  const gw = {
    on: (fn: Listener) => {
      listeners.add(fn)
      return () => {
        listeners.delete(fn)
      }
    },
  }
  const emit = (event: WsEvent) => {
    for (const fn of listeners) fn(event)
  }
  return { gw: gw as unknown as GatewaySocket, emit, listeners }
}

function setup(playerId: string | undefined) {
  const { gw, emit, listeners } = fakeGateway()
  useSocketStore.setState({ gateway: gw })
  const client = new QueryClient()
  const invalidate = vi.spyOn(client, 'invalidateQueries')
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  )
  const view = renderHook(() => useNotificationEvents(playerId), { wrapper })
  return { emit, invalidate, listeners, view }
}

function notification(type: string): WsEvent {
  return {
    type: 'notification_received',
    payload: {
      id: 'n1',
      player_id: 'p-me',
      type,
      payload: {},
      created_at: '2026-12-30T00:00:00Z',
    },
  } as WsEvent
}

const received = notification('friend_request')

describe('useNotificationEvents', () => {
  afterEach(() => {
    useSocketStore.setState({ gateway: null })
  })

  it('refetches the notification list when a notification arrives', () => {
    const { emit, invalidate } = setup('p-me')
    act(() => emit(received))
    expect(invalidate).toHaveBeenCalledWith({ queryKey: keys.notifications('p-me') })
  })

  it('refetches the friends lists on a friend request', () => {
    const { emit, invalidate } = setup('p-me')
    act(() => emit(received))
    expect(invalidate).toHaveBeenCalledWith({ queryKey: keys.friends('p-me') })
  })

  it('refetches the friends lists when a request is accepted', () => {
    const { emit, invalidate } = setup('p-me')
    act(() => emit(notification('friend_request_accepted')))
    expect(invalidate).toHaveBeenCalledWith({ queryKey: keys.friends('p-me') })
  })

  it('leaves the friends lists alone for other notifications', () => {
    const { emit, invalidate } = setup('p-me')
    act(() => emit(notification('room_invitation')))
    expect(invalidate).toHaveBeenCalledWith({ queryKey: keys.notifications('p-me') })
    expect(invalidate).not.toHaveBeenCalledWith({ queryKey: keys.friends('p-me') })
  })

  it('ignores other gateway events', () => {
    const { emit, invalidate } = setup('p-me')
    act(() => emit({ type: 'ws_connected', payload: null }))
    expect(invalidate).not.toHaveBeenCalled()
  })

  it('does not listen without a player', () => {
    const { listeners } = setup(undefined)
    expect(listeners.size).toBe(0)
  })

  it('stops listening on unmount', () => {
    const { listeners, view } = setup('p-me')
    expect(listeners.size).toBe(1)
    view.unmount()
    expect(listeners.size).toBe(0)
  })
})

// The server's own encoding of the event, written by notification-service's
// TestWSGolden. A field renamed there or in the frontend types fails here.
describe('useNotificationEvents with the server wire format', () => {
  const NOTIFICATION_KEYS: KeyList<WsPayloadNotificationReceived> = {
    id: true,
    player_id: true,
    type: true,
    payload: true,
    read_at: true,
    action_taken: true,
    action_expires_at: true,
    created_at: true,
  }

  afterEach(() => {
    useSocketStore.setState({ gateway: null })
  })

  it('reads notification_received through the notification schema', () => {
    const event = wireEvent(notificationWire, 'notification_received')
    expectKnownKeys(event.payload, NOTIFICATION_KEYS, 'notification_received')
    expect(notificationSchema.safeParse(event.payload).success, 'matches the schema').toBe(true)
    // The schema leaves the inner payload untyped; the list renders its fields.
    const FRIEND_REQUEST_KEYS: KeyList<NotificationPayloadFriendRequest> = {
      from_player_id: true,
      from_username: true,
    }
    const inner = event.payload.payload as NotificationPayloadFriendRequest
    expectKnownKeys(inner, FRIEND_REQUEST_KEYS, 'notification_received.payload')
    expect(inner.from_player_id).toBeTypeOf('string')
    expect(inner.from_username).toBeTypeOf('string')

    const { emit, invalidate } = setup(event.payload.player_id)
    act(() => emit(event))
    expect(invalidate).toHaveBeenCalledWith({
      queryKey: keys.notifications(event.payload.player_id),
    })
    // A friend request also refreshes the friends lists, keyed on its type.
    expect(invalidate).toHaveBeenCalledWith({ queryKey: keys.friends(event.payload.player_id) })
  })
})
