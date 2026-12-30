import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { GatewaySocket, WsEvent } from '@/lib/ws'
import { useRoomStore } from '@/stores/roomStore'
import { useSocketStore } from '@/stores/socketStore'
import { GatewayNotices } from '@/ui/GatewayNotices'
import { ToastProvider } from '@/ui/Toast'

const navigate = vi.fn()
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => navigate }))

/** Minimal gateway: records listeners and lets the test emit events. */
function fakeGateway() {
  const handlers = new Set<(e: WsEvent) => void>()
  return {
    url: 'ws://test/ws/players/p1',
    on: (h: (e: WsEvent) => void) => {
      handlers.add(h)
      return () => handlers.delete(h)
    },
    close: vi.fn(),
    emit: (e: WsEvent) => {
      for (const h of handlers) h(e)
    },
  }
}

let gw: ReturnType<typeof fakeGateway>

beforeEach(() => {
  vi.useFakeTimers()
  navigate.mockClear()
  useRoomStore.setState({ roomAccessLost: null })
  gw = fakeGateway()
  useSocketStore.setState({ gateway: gw as unknown as GatewaySocket })
})

afterEach(() => {
  useSocketStore.setState({ gateway: null })
  vi.useRealTimers()
})

function renderNotices() {
  return render(
    <ToastProvider>
      <GatewayNotices />
    </ToastProvider>,
  )
}

describe('GatewayNotices', () => {
  it('announces too many tabs once per streak', () => {
    renderNotices()
    act(() => {
      gw.emit({ type: 'ws_too_many_tabs', payload: null })
      gw.emit({ type: 'ws_too_many_tabs', payload: null })
    })
    const region = screen.getByTestId('toast-live-region')
    expect(region).toHaveAttribute('aria-live', 'polite')
    expect(screen.getAllByText(/Too many tabs are open/)).toHaveLength(1)

    // A successful connection ends the streak.
    act(() => {
      vi.advanceTimersByTime(5000)
      gw.emit({ type: 'ws_connected', payload: null })
      gw.emit({ type: 'ws_too_many_tabs', payload: null })
    })
    expect(screen.getAllByText(/Too many tabs are open/)).toHaveLength(1)
  })

  it('returns to the lobby with a notice when the viewed room drops this tab', () => {
    renderNotices()
    act(() => {
      useRoomStore.setState({ roomAccessLost: 'room-1' })
    })

    expect(navigate).toHaveBeenCalledWith({ to: '/' })
    expect(useRoomStore.getState().roomAccessLost).toBeNull()
    const region = screen.getByTestId('toast-live-region')
    expect(region).toHaveTextContent('You no longer have access to that room')
  })

  it('does nothing while no room access was lost', () => {
    renderNotices()
    expect(navigate).not.toHaveBeenCalled()
  })
})
