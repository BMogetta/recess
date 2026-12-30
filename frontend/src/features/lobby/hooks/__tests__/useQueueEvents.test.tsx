import { act, renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { GatewaySocket, WsEvent } from '@/lib/ws'
import { QueueStatus, useQueueStore } from '@/stores/queueStore'
import { useSocketStore } from '@/stores/socketStore'
import { useQueueEvents } from '../useQueueEvents'

const navigate = vi.fn()

vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => navigate,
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

const matchFound: WsEvent = {
  type: 'match_found',
  payload: { match_id: 'm1', quality: 1, timeout: 30 },
}

describe('useQueueEvents', () => {
  beforeEach(() => {
    navigate.mockReset()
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
})
