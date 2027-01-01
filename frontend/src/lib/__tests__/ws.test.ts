import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { resetAuthRefreshForTests } from '../authRefresh'
import { GatewaySocket, type WsEvent } from '../ws'

// Stub dependencies
vi.mock('../telemetry', () => ({
  emitErrorLog: vi.fn(),
}))
vi.mock('../device', () => ({
  getDeviceContextAttrs: () => ({}),
}))

// --- Mock WebSocket ----------------------------------------------------------

class MockWebSocket {
  static instances: MockWebSocket[] = []
  static readonly OPEN = 1
  onopen: (() => void) | null = null
  onmessage: ((e: { data: string }) => void) | null = null
  onclose: ((e: { code: number }) => void) | null = null
  readyState = 0
  closed = false
  sent: string[] = []

  constructor(public url: string) {
    MockWebSocket.instances.push(this)
  }

  close() {
    this.closed = true
  }

  send(data: string) {
    this.sent.push(data)
  }

  // Test helpers
  simulateOpen() {
    this.readyState = 1
    this.onopen?.()
  }
  simulateMessage(data: unknown) {
    this.onmessage?.({ data: JSON.stringify(data) })
  }
  simulateClose(code = 1006) {
    this.readyState = 3
    this.onclose?.({ code })
  }
}

// --- Setup -------------------------------------------------------------------

let mockFetch: ReturnType<typeof vi.fn>

beforeEach(() => {
  resetAuthRefreshForTests()
  localStorage.clear()
  vi.useFakeTimers()
  MockWebSocket.instances = []
  vi.stubGlobal('WebSocket', MockWebSocket)
  mockFetch = vi.fn()
  vi.stubGlobal('fetch', mockFetch)
  Object.defineProperty(window, 'location', {
    value: { href: '' },
    writable: true,
    configurable: true,
  })
})

afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

// --- GatewaySocket tests -----------------------------------------------------

describe('GatewaySocket', () => {
  it('emits ws_connected on open', async () => {
    const socket = new GatewaySocket('ws://test/gateway')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()

    MockWebSocket.instances[0].simulateOpen()

    expect(handler).toHaveBeenCalledWith({ type: 'ws_connected', payload: null })
  })

  it('forwards parsed messages to handlers', async () => {
    const socket = new GatewaySocket('ws://test/gateway')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    const event: WsEvent = { type: 'move_applied', payload: {} as never }
    MockWebSocket.instances[0].simulateMessage(event)

    expect(handler).toHaveBeenCalledWith(event)
  })

  it('ignores malformed messages', async () => {
    const socket = new GatewaySocket('ws://test/gateway')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    // Send raw non-JSON
    MockWebSocket.instances[0].onmessage?.({ data: 'not json{' })

    // Only ws_connected should have been called, no crash
    expect(handler).toHaveBeenCalledTimes(1)
  })

  it('reconnects with exponential backoff', async () => {
    vi.spyOn(Math, 'random').mockReturnValue(0)
    const socket = new GatewaySocket('ws://test/gateway')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    // First disconnect
    MockWebSocket.instances[0].simulateClose()
    expect(handler).toHaveBeenCalledWith({ type: 'ws_reconnecting', payload: null })

    // Should create new WS after 500ms (500 * 2^0)
    await vi.advanceTimersByTimeAsync(500)
    expect(MockWebSocket.instances).toHaveLength(2)

    // Second disconnect: a failed handshake, probed first (network error
    // here), then a counted retry
    MockWebSocket.instances[1].simulateClose()
    // Should wait 1000ms (500 * 2^1)
    await vi.advanceTimersByTimeAsync(999)
    expect(MockWebSocket.instances).toHaveLength(2)
    await vi.advanceTimersByTimeAsync(1)
    expect(MockWebSocket.instances).toHaveLength(3)
  })

  it('shortens backoff delays by a random share (jitter)', async () => {
    vi.spyOn(Math, 'random').mockReturnValue(1)
    const socket = new GatewaySocket('ws://test/gateway')
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    MockWebSocket.instances[0].simulateClose()
    // 500ms base shortened by 30%
    await vi.advanceTimersByTimeAsync(349)
    expect(MockWebSocket.instances).toHaveLength(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(MockWebSocket.instances).toHaveLength(2)
  })

  it('stops reconnecting after MAX_ATTEMPTS and emits ws_disconnected', async () => {
    const socket = new GatewaySocket('ws://test/gateway')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    // Simulate 10 consecutive disconnects
    for (let i = 0; i < 10; i++) {
      const ws = MockWebSocket.instances[MockWebSocket.instances.length - 1]
      ws.simulateClose()
      await vi.advanceTimersByTimeAsync(30_000) // enough for any backoff
    }

    const events = handler.mock.calls.map((c: unknown[]) => (c[0] as WsEvent).type)
    expect(events.filter(e => e === 'ws_disconnected')).toHaveLength(1)

    // No more WS instances created after the 10th failure
    const countBefore = MockWebSocket.instances.length
    await vi.advanceTimersByTimeAsync(60_000)
    expect(MockWebSocket.instances).toHaveLength(countBefore)
  })

  it('resets attempt count on successful connection', async () => {
    const socket = new GatewaySocket('ws://test/gateway')
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    // Disconnect + reconnect
    MockWebSocket.instances[0].simulateClose()
    await vi.advanceTimersByTimeAsync(500)
    MockWebSocket.instances[1].simulateOpen() // success resets counter

    // Should be able to do 10 more attempts from scratch
    for (let i = 0; i < 9; i++) {
      MockWebSocket.instances[MockWebSocket.instances.length - 1].simulateClose()
      await vi.advanceTimersByTimeAsync(30_000)
    }
    // After 9 failures we should still get a reconnect (not disconnected yet)
    expect(MockWebSocket.instances.length).toBeGreaterThan(10)
  })

  it('handles auth close (4001) with successful refresh', async () => {
    mockFetch.mockResolvedValue({ ok: true })
    const socket = new GatewaySocket('ws://test/gateway')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    MockWebSocket.instances[0].simulateClose(4001)

    // Let the async refresh resolve
    await vi.advanceTimersByTimeAsync(0)

    expect(mockFetch).toHaveBeenCalledWith(
      '/auth/refresh',
      expect.objectContaining({ method: 'POST' }),
    )
    // A token rotation is invisible: no reconnecting state.
    expect(handler).not.toHaveBeenCalledWith({ type: 'ws_reconnecting', payload: null })
    expect(MockWebSocket.instances).toHaveLength(2) // reconnected
  })

  it('handles auth close (4001) with failed refresh → redirects to login', async () => {
    mockFetch.mockResolvedValue({ ok: false, status: 401 })
    const socket = new GatewaySocket('ws://test/gateway')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    MockWebSocket.instances[0].simulateClose(4001)

    await vi.advanceTimersByTimeAsync(0)

    expect(handler).toHaveBeenCalledWith({ type: 'ws_disconnected', payload: null })
    expect(window.location.href).toBe('/login')
  })

  it('waits out a signing outage on 4001 and reconnects once refresh works', async () => {
    vi.spyOn(Math, 'random').mockReturnValue(0)
    const unavailable = () =>
      Promise.resolve(
        new Response(JSON.stringify({ error: 'signing_unavailable' }), { status: 503 }),
      )
    mockFetch.mockImplementation(unavailable)
    const socket = new GatewaySocket('ws://test/gateway')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    MockWebSocket.instances[0].simulateClose(4001)
    await vi.advanceTimersByTimeAsync(0)

    // Still signed in: no disconnect, no redirect, no new socket yet.
    expect(handler).toHaveBeenCalledWith({ type: 'ws_reconnecting', payload: null })
    expect(handler).not.toHaveBeenCalledWith({ type: 'ws_disconnected', payload: null })
    expect(window.location.href).toBe('')
    expect(MockWebSocket.instances).toHaveLength(1)

    // Many outage rounds never exhaust the auth retry budget.
    await vi.advanceTimersByTimeAsync(5000 + 10_000 + 20_000)
    expect(MockWebSocket.instances).toHaveLength(1)

    mockFetch.mockResolvedValue({ ok: true })
    await vi.advanceTimersByTimeAsync(40_000)
    expect(MockWebSocket.instances).toHaveLength(2)
    expect(window.location.href).toBe('')
  })

  it('waits out a network error on 4001 instead of signing out', async () => {
    vi.spyOn(Math, 'random').mockReturnValue(0)
    mockFetch.mockRejectedValue(new TypeError('Failed to fetch'))
    const socket = new GatewaySocket('ws://test/gateway')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    MockWebSocket.instances[0].simulateClose(4001)
    await vi.advanceTimersByTimeAsync(0)
    expect(handler).not.toHaveBeenCalledWith({ type: 'ws_disconnected', payload: null })
    expect(window.location.href).toBe('')

    mockFetch.mockResolvedValue({ ok: true })
    await vi.advanceTimersByTimeAsync(5000)
    expect(MockWebSocket.instances).toHaveLength(2)
  })

  it('stops waiting for signing when closed', async () => {
    vi.spyOn(Math, 'random').mockReturnValue(0)
    mockFetch.mockResolvedValueOnce(
      new Response(JSON.stringify({ error: 'signing_unavailable' }), { status: 503 }),
    )
    const socket = new GatewaySocket('ws://test/gateway')
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()
    MockWebSocket.instances[0].simulateClose(4001)
    await vi.advanceTimersByTimeAsync(0)

    socket.close()
    mockFetch.mockResolvedValue({ ok: true })
    await vi.advanceTimersByTimeAsync(5000)
    expect(MockWebSocket.instances).toHaveLength(1)
  })

  it('handles auth close (1008) with redirect', async () => {
    mockFetch.mockResolvedValue({ ok: false, status: 401 })
    const socket = new GatewaySocket('ws://test/gateway')
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    MockWebSocket.instances[0].simulateClose(1008)
    await vi.advanceTimersByTimeAsync(0)

    expect(window.location.href).toBe('/login')
  })

  it('unsubscribe removes handler', async () => {
    const socket = new GatewaySocket('ws://test/gateway')
    const handler = vi.fn()
    const off = socket.on(handler)
    socket.connect()

    off()
    MockWebSocket.instances[0].simulateOpen()

    expect(handler).not.toHaveBeenCalled()
  })

  it('close prevents reconnection', async () => {
    const socket = new GatewaySocket('ws://test/gateway')
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    socket.close()
    expect(MockWebSocket.instances[0].closed).toBe(true)

    // No reconnection timer fires
    await vi.advanceTimersByTimeAsync(60_000)
    expect(MockWebSocket.instances).toHaveLength(1)
  })

  it('connect is idempotent when already connected', async () => {
    const socket = new GatewaySocket('ws://test/gateway')
    socket.connect()
    socket.connect() // should not create a second WS

    expect(MockWebSocket.instances).toHaveLength(1)
  })

  it('backoff is capped at MAX_BACKOFF_MS (30s)', async () => {
    const socket = new GatewaySocket('ws://test/gateway')
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    // Simulate 8 disconnects to get high backoff
    for (let i = 0; i < 8; i++) {
      MockWebSocket.instances[MockWebSocket.instances.length - 1].simulateClose()
      await vi.advanceTimersByTimeAsync(30_000)
    }

    const countBefore = MockWebSocket.instances.length
    MockWebSocket.instances[MockWebSocket.instances.length - 1].simulateClose()

    // Even at attempt 9, should reconnect within 30s
    await vi.advanceTimersByTimeAsync(30_000)
    expect(MockWebSocket.instances.length).toBe(countBefore + 1)
  })

  // --- Room subscription -----------------------------------------------------

  it('subscribeRoom sends subscribe_room control message', async () => {
    const socket = new GatewaySocket('ws://test/gateway')
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    socket.subscribeRoom('room-42')

    expect(MockWebSocket.instances[0].sent).toContainEqual(
      JSON.stringify({ action: 'subscribe_room', room_id: 'room-42' }),
    )
  })

  it('unsubscribeRoom sends unsubscribe_room control message', async () => {
    const socket = new GatewaySocket('ws://test/gateway')
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    socket.subscribeRoom('room-42')
    socket.unsubscribeRoom()

    expect(MockWebSocket.instances[0].sent).toContainEqual(
      JSON.stringify({ action: 'unsubscribe_room' }),
    )
  })

  it('re-subscribes to active room on reconnect', async () => {
    const socket = new GatewaySocket('ws://test/gateway')
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    socket.subscribeRoom('room-7')

    // Disconnect + reconnect
    MockWebSocket.instances[0].simulateClose()
    await vi.advanceTimersByTimeAsync(500)
    MockWebSocket.instances[1].simulateOpen()

    // The second WS should have sent a subscribe_room message on open
    expect(MockWebSocket.instances[1].sent).toContainEqual(
      JSON.stringify({ action: 'subscribe_room', room_id: 'room-7' }),
    )
  })
  // --- Close codes and handshake probe ---------------------------------------
  it('1012 (service restart) reconnects after a random delay and resubscribes the room', async () => {
    vi.spyOn(Math, 'random').mockReturnValue(0.5)
    const socket = new GatewaySocket('ws://test/ws/players/p1')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()
    socket.subscribeRoom('room-9')
    handler.mockClear()

    MockWebSocket.instances[0].simulateClose(1012)
    // 250ms minimum plus half of the 2000ms jitter
    await vi.advanceTimersByTimeAsync(1249)
    expect(MockWebSocket.instances).toHaveLength(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(MockWebSocket.instances).toHaveLength(2)

    MockWebSocket.instances[1].simulateOpen()
    expect(MockWebSocket.instances[1].sent).toContainEqual(
      JSON.stringify({ action: 'subscribe_room', room_id: 'room-9' }),
    )
    const types = handler.mock.calls.map((c: unknown[]) => (c[0] as WsEvent).type)
    // Silent for the player: no reconnecting banner, but ws_connected so
    // the game refetches its state.
    expect(types).toEqual(['ws_connected'])
    expect(mockFetch).not.toHaveBeenCalled()
  })

  it('1012 delays are spread between 250ms and 2250ms', async () => {
    for (const [r, delay] of [
      [0, 250],
      [0.999, 2248],
    ] as const) {
      vi.spyOn(Math, 'random').mockReturnValue(r)
      MockWebSocket.instances = []
      const socket = new GatewaySocket('ws://test/ws/players/p1')
      socket.connect()
      MockWebSocket.instances[0].simulateOpen()
      MockWebSocket.instances[0].simulateClose(1012)
      await vi.advanceTimersByTimeAsync(delay - 1)
      expect(MockWebSocket.instances).toHaveLength(1)
      await vi.advanceTimersByTimeAsync(1)
      expect(MockWebSocket.instances).toHaveLength(2)
      socket.close()
    }
  })

  it('1012 never counts toward the retry limit', async () => {
    const socket = new GatewaySocket('ws://test/ws/players/p1')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()
    for (let i = 0; i < 15; i++) {
      MockWebSocket.instances[MockWebSocket.instances.length - 1].simulateOpen()
      MockWebSocket.instances[MockWebSocket.instances.length - 1].simulateClose(1012)
      await vi.advanceTimersByTimeAsync(3000)
    }
    expect(MockWebSocket.instances).toHaveLength(16)
    const types = handler.mock.calls.map((c: unknown[]) => (c[0] as WsEvent).type)
    expect(types).not.toContain('ws_disconnected')
    expect(types).not.toContain('ws_reconnecting')
  })

  it('a failed reconnect after 1012 falls back to the probed, counted retry', async () => {
    vi.spyOn(Math, 'random').mockReturnValue(0)
    mockFetch.mockResolvedValue({ ok: false, status: 503 })
    const socket = new GatewaySocket('ws://test/ws/players/p1')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()
    MockWebSocket.instances[0].simulateClose(1012)
    await vi.advanceTimersByTimeAsync(250)
    expect(MockWebSocket.instances).toHaveLength(2)

    // Reached the draining replica again before readiness pulled it: 503.
    MockWebSocket.instances[1].simulateClose(1006)
    await vi.advanceTimersByTimeAsync(0)
    expect(mockFetch).toHaveBeenCalledWith('http://test/ws/players/p1', { credentials: 'include' })
    expect(handler).toHaveBeenCalledWith({ type: 'ws_reconnecting', payload: null })
    await vi.advanceTimersByTimeAsync(500)
    expect(MockWebSocket.instances).toHaveLength(3)
  })

  it('4001 refreshes, reconnects and re-subscribes the active room', async () => {
    mockFetch.mockResolvedValue({ ok: true })
    const socket = new GatewaySocket('ws://test/ws/players/p1')
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()
    socket.subscribeRoom('room-9')

    MockWebSocket.instances[0].simulateClose(4001)
    await vi.advanceTimersByTimeAsync(0)

    expect(MockWebSocket.instances).toHaveLength(2)
    MockWebSocket.instances[1].simulateOpen()
    expect(MockWebSocket.instances[1].sent).toContainEqual(
      JSON.stringify({ action: 'subscribe_room', room_id: 'room-9' }),
    )
  })

  it('4003 does not reconnect and sends the user to /login', async () => {
    const socket = new GatewaySocket('ws://test/ws/players/p1')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()

    MockWebSocket.instances[0].simulateClose(4003)
    await vi.advanceTimersByTimeAsync(60_000)

    expect(handler).toHaveBeenCalledWith({ type: 'ws_disconnected', payload: null })
    expect(window.location.href).toBe('/login')
    expect(MockWebSocket.instances).toHaveLength(1)
    expect(mockFetch).not.toHaveBeenCalled()
  })

  it('probes a failed handshake over http and refreshes on 401', async () => {
    mockFetch.mockImplementation(async (url: string) =>
      url === '/auth/refresh' ? { ok: true, status: 204 } : { ok: false, status: 401 },
    )
    const socket = new GatewaySocket('wss://test/ws/players/p1')
    socket.connect()
    MockWebSocket.instances[0].simulateClose(1006) // never opened

    await vi.advanceTimersByTimeAsync(0)

    expect(mockFetch).toHaveBeenNthCalledWith(
      1,
      'https://test/ws/players/p1',
      expect.objectContaining({ credentials: 'include' }),
    )
    expect(mockFetch).toHaveBeenNthCalledWith(
      2,
      '/auth/refresh',
      expect.objectContaining({ method: 'POST' }),
    )
    expect(MockWebSocket.instances).toHaveLength(2)
  })

  it('gives up after repeated 401 handshakes despite successful refreshes', async () => {
    mockFetch.mockImplementation(async (url: string) =>
      url === '/auth/refresh' ? { ok: true, status: 204 } : { ok: false, status: 401 },
    )
    const socket = new GatewaySocket('ws://test/ws/players/p1')
    socket.connect()
    for (let i = 0; i < 5; i++) {
      const last = MockWebSocket.instances[MockWebSocket.instances.length - 1]
      last.simulateClose(1006)
      localStorage.clear() // force a real refresh each round
      await vi.advanceTimersByTimeAsync(0)
    }
    expect(window.location.href).toBe('/login')
    expect(MockWebSocket.instances.length).toBeLessThanOrEqual(3)
  })

  it('stops on a 403 handshake (banned)', async () => {
    mockFetch.mockResolvedValue({ ok: false, status: 403 })
    const socket = new GatewaySocket('ws://test/ws/players/p1')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()
    MockWebSocket.instances[0].simulateClose(1006)

    await vi.advanceTimersByTimeAsync(120_000)

    expect(handler).toHaveBeenCalledWith({ type: 'ws_disconnected', payload: null })
    expect(MockWebSocket.instances).toHaveLength(1)
  })

  it('a 429 handshake backs off longer and never counts toward the retry limit', async () => {
    vi.spyOn(Math, 'random').mockReturnValue(0)
    mockFetch.mockResolvedValue({ ok: false, status: 429 })
    const socket = new GatewaySocket('ws://test/ws/players/p1')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()

    MockWebSocket.instances[0].simulateClose(1006)
    await vi.advanceTimersByTimeAsync(9999)
    expect(MockWebSocket.instances).toHaveLength(1) // not the 500ms retry
    await vi.advanceTimersByTimeAsync(1)
    expect(MockWebSocket.instances).toHaveLength(2)

    // Far more than MAX_ATTEMPTS rounds: still retrying, never disconnected.
    for (let i = 0; i < 12; i++) {
      MockWebSocket.instances[MockWebSocket.instances.length - 1].simulateClose(1006)
      await vi.advanceTimersByTimeAsync(60_000)
    }
    expect(MockWebSocket.instances).toHaveLength(14)
    const types = handler.mock.calls.map((c: unknown[]) => (c[0] as WsEvent).type)
    expect(types).toContain('ws_too_many_tabs')
    expect(types).not.toContain('ws_disconnected')
    expect(types).not.toContain('ws_reconnecting')
  })

  it('room_unsubscribed for the active room is never re-subscribed on reconnect', async () => {
    const socket = new GatewaySocket('ws://test/ws/players/p1')
    const handler = vi.fn()
    socket.on(handler)
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()
    socket.subscribeRoom('room-5')

    MockWebSocket.instances[0].simulateMessage({
      type: 'room_unsubscribed',
      payload: { room_id: 'room-5' },
    })
    expect(handler).toHaveBeenCalledWith({
      type: 'room_unsubscribed',
      payload: { room_id: 'room-5' },
    })

    MockWebSocket.instances[0].simulateClose()
    await vi.advanceTimersByTimeAsync(500)
    MockWebSocket.instances[1].simulateOpen()
    expect(MockWebSocket.instances[1].sent).toHaveLength(0)
  })

  it('room_unsubscribed for another room keeps the active subscription', async () => {
    const socket = new GatewaySocket('ws://test/ws/players/p1')
    socket.connect()
    MockWebSocket.instances[0].simulateOpen()
    socket.subscribeRoom('room-5')

    MockWebSocket.instances[0].simulateMessage({
      type: 'room_unsubscribed',
      payload: { room_id: 'room-old' },
    })
    MockWebSocket.instances[0].simulateClose()
    await vi.advanceTimersByTimeAsync(500)
    MockWebSocket.instances[1].simulateOpen()
    expect(MockWebSocket.instances[1].sent).toContainEqual(
      JSON.stringify({ action: 'subscribe_room', room_id: 'room-5' }),
    )
  })
})
