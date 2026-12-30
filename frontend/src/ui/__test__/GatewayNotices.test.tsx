import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { GatewaySocket, WsEvent } from '@/lib/ws'
import { useSocketStore } from '@/stores/socketStore'
import { GatewayNotices } from '@/ui/GatewayNotices'
import { ToastProvider } from '@/ui/Toast'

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
})
