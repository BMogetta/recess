import { act, renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { GatewaySocket, WsEvent, WsPayloadMatchFound, WsPayloadMatchReady } from '@/lib/ws'
import { QueueStatus, useQueueStore } from '@/stores/queueStore'
import { useSocketStore } from '@/stores/socketStore'
import { expectKnownKeys, type KeyList, wireEvent } from '@/test/wireFixtures'
import matchFoundWire from '../../../../../../services/match-service/internal/queue/testdata/ws/match_found.json' with {
  type: 'json',
}
import matchReadyWire from '../../../../../../services/match-service/internal/queue/testdata/ws/match_ready.json' with {
  type: 'json',
}
import { useQueueEvents } from '../useQueueEvents'

const navigate = vi.fn()
const status = vi.fn()
const playUiSound = vi.fn()

vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => navigate,
}))

vi.mock('../../api', () => ({
  queue: { status: () => status() },
}))

vi.mock('@/lib/sfx', () => ({
  playUiSound: (name: string) => playUiSound(name),
}))

type Listener = (event: WsEvent) => void

function fakeGateway() {
  const listeners = new Set<Listener>()
  const gw = {
    on: (fn: Listener) => {
      listeners.add(fn)
      return () => listeners.delete(fn)
    },
    subscribeRoom: vi.fn(),
    unsubscribeRoom: vi.fn(),
  }
  const emit = (event: WsEvent) => {
    for (const fn of listeners) fn(event)
  }
  return { gw: gw as unknown as GatewaySocket, emit }
}

function setup() {
  const { gw, emit } = fakeGateway()
  useSocketStore.setState({ gateway: gw })
  renderHook(() => useQueueEvents())
  return emit
}

/** Mounts the hook and lets its initial status read (idle) settle. */
async function setupSettled() {
  const emit = setup()
  await act(async () => {})
  return emit
}

const matchFound: WsEvent = {
  type: 'match_found',
  payload: { match_id: 'm1', quality: 1, timeout: 30 },
}

describe('useQueueEvents', () => {
  beforeEach(() => {
    navigate.mockReset()
    playUiSound.mockReset()
    status.mockReset()
    status.mockResolvedValue({ status: 'idle' })
    useQueueStore.getState().clearQueue()
  })

  it('records a proposal without the lobby mounted', () => {
    const emit = setup()
    act(() => emit(matchFound))
    expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.MatchFound)
    expect(useQueueStore.getState().matchId).toBe('m1')
  })

  it('clears the match proposal when the ranked game starts', () => {
    const emit = setup()
    act(() => emit(matchFound))
    act(() => emit({ type: 'match_ready', payload: { room_id: 'r1', session_id: 's1' } }))

    expect(navigate).toHaveBeenCalledWith({
      to: '/game/$sessionId',
      params: { sessionId: 's1' },
    })
    const state = useQueueStore.getState()
    expect(state.queueStatus).toBe(QueueStatus.Idle)
    expect(state.matchId).toBeNull()
  })

  it.each(['opponent_declined', 'opponent_timeout', 'opponent_left', 'match_start_failed'])(
    'shows the search again when re-queued (%s)',
    reason => {
      const emit = setup()
      act(() => emit(matchFound))
      act(() => emit({ type: 'queue_joined', payload: { match_id: 'm1', reason } }))
      expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.Queued)
      expect(useQueueStore.getState().matchId).toBeNull()
    },
  )

  it.each([
    { type: 'match_cancelled', payload: { match_id: 'm1', reason: 'opponent_declined' } },
    { type: 'queue_left', payload: { reason: 'queue_timeout' } },
  ] as WsEvent[])('goes idle on $type', event => {
    const emit = setup()
    act(() => emit(matchFound))
    act(() => emit(event))
    expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.Idle)
  })

  it('reads the status once on mount, in case the socket opened first', async () => {
    status.mockResolvedValue({ status: 'match_found', match_id: 'm9' })
    await setupSettled()
    expect(status).toHaveBeenCalledTimes(1)
    expect(useQueueStore.getState().matchId).toBe('m9')
  })

  it('shows a proposal made while the socket was down on reconnect', async () => {
    const emit = await setupSettled()
    act(() =>
      emit({ type: 'queue_joined', payload: { match_id: 'm0', reason: 'opponent_declined' } }),
    )
    status.mockResolvedValue({
      status: 'match_found',
      match_id: 'm1',
      accepted: false,
      expires_in_secs: 12,
    })
    await act(async () => emit({ type: 'ws_connected', payload: null }))

    expect(status).toHaveBeenCalledTimes(2)
    expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.MatchFound)
    expect(useQueueStore.getState().matchId).toBe('m1')
    expect(playUiSound).toHaveBeenCalledWith('match_found')
  })

  it('does not replay the sound for a proposal already shown', async () => {
    const emit = await setupSettled()
    act(() => emit(matchFound))
    playUiSound.mockReset()
    status.mockResolvedValue({ status: 'match_found', match_id: 'm1' })
    await act(async () => emit({ type: 'ws_connected', payload: null }))
    expect(useQueueStore.getState().matchId).toBe('m1')
    expect(playUiSound).not.toHaveBeenCalled()
  })

  it('plays the sound once when the status read beats the match_found event', async () => {
    const emit = await setupSettled()
    status.mockResolvedValue({ status: 'match_found', match_id: 'm1' })
    await act(async () => emit({ type: 'ws_connected', payload: null }))
    act(() => emit(matchFound))
    expect(playUiSound).toHaveBeenCalledTimes(1)
    expect(useQueueStore.getState().matchId).toBe('m1')
  })

  it('keeps an event that arrived while the status was in flight', async () => {
    const emit = await setupSettled()
    let resolve: (v: unknown) => void = () => {}
    status.mockReturnValue(
      new Promise(r => {
        resolve = r
      }),
    )
    act(() => emit({ type: 'ws_connected', payload: null }))
    act(() => emit(matchFound))
    await act(async () => resolve({ status: 'idle' }))
    expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.MatchFound)
  })

  it('ignores a failed status read', async () => {
    const emit = await setupSettled()
    act(() => emit(matchFound))
    status.mockRejectedValue(new Error('offline'))
    await act(async () => emit({ type: 'ws_connected', payload: null }))
    expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.MatchFound)
  })
})

// The server's own encoding of these events, written by match-service's
// TestWSGolden. A field renamed there or in the frontend types fails here.
describe('useQueueEvents with the server wire format', () => {
  const MATCH_FOUND_KEYS: KeyList<WsPayloadMatchFound> = {
    match_id: true,
    quality: true,
    timeout: true,
  }
  const MATCH_READY_KEYS: KeyList<WsPayloadMatchReady> = { room_id: true, session_id: true }

  beforeEach(() => {
    navigate.mockReset()
    status.mockReset()
    status.mockResolvedValue({ status: 'idle' })
    useQueueStore.getState().clearQueue()
  })

  it('reads match_found and match_ready', () => {
    const found = wireEvent(matchFoundWire, 'match_found')
    const ready = wireEvent(matchReadyWire, 'match_ready')
    expectKnownKeys(found.payload, MATCH_FOUND_KEYS, 'match_found')
    expectKnownKeys(ready.payload, MATCH_READY_KEYS, 'match_ready')
    expect(found.payload.quality).toBeTypeOf('number')
    expect(found.payload.timeout).toBeTypeOf('number')

    const emit = setup()
    act(() => emit(found))
    expect(useQueueStore.getState().matchId).toBe(found.payload.match_id)
    act(() => emit(ready))
    expect(navigate).toHaveBeenCalledWith({
      to: '/game/$sessionId',
      params: { sessionId: ready.payload.session_id },
    })
    expect(ready.payload.room_id).toBeTypeOf('string')
  })
})
