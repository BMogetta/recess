import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { keys } from '@/lib/queryClient'
import type { GatewaySocket, WsEvent } from '@/lib/ws'
import { useSocketStore } from '@/stores/socketStore'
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

const received = {
  type: 'notification_received',
  payload: {
    id: 'n1',
    player_id: 'p-me',
    type: 'friend_request',
    payload: {},
    created_at: '2026-12-30T00:00:00Z',
  },
} as WsEvent

describe('useNotificationEvents', () => {
  afterEach(() => {
    useSocketStore.setState({ gateway: null })
  })

  it('refetches the notification list when a notification arrives', () => {
    const { emit, invalidate } = setup('p-me')
    act(() => emit(received))
    expect(invalidate).toHaveBeenCalledWith({ queryKey: keys.notifications('p-me') })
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
