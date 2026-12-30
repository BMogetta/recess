import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { GatewaySocket, WsEvent } from '@/lib/ws'
import { QueueStatus, useQueueStore } from '@/stores/queueStore'
import { useSocketStore } from '@/stores/socketStore'
import { useAppStore } from '@/stores/store'
import { NewGamePanel } from '../components/NewGamePanel'

const navigate = vi.fn()

vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => navigate,
}))

vi.mock('@unleash/proxy-client-react', () => ({
  useFlag: () => true,
  useFlagsStatus: () => ({ flagsReady: true }),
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

function renderPanel() {
  const qc = new QueryClient()
  return render(
    <QueryClientProvider client={qc}>
      <NewGamePanel gameList={[]} effectiveGame='tictactoe' onGameChange={() => {}} />
    </QueryClientProvider>,
  )
}

describe('NewGamePanel queue events', () => {
  beforeEach(() => {
    navigate.mockReset()
    useQueueStore.getState().clearQueue()
    useAppStore.setState({
      player: { id: 'p1', username: 'alice', role: 'user' } as never,
    })
  })

  it('clears the match proposal when the ranked game starts', () => {
    const { gw, emit } = fakeGateway()
    useSocketStore.setState({ gateway: gw })
    renderPanel()

    act(() => emit({ type: 'match_found', payload: { match_id: 'm1', quality: 1, timeout: 30 } }))
    expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.MatchFound)

    act(() => emit({ type: 'match_ready', payload: { room_id: 'r1', session_id: 's1' } }))

    expect(navigate).toHaveBeenCalledWith({
      to: '/game/$sessionId',
      params: { sessionId: 's1' },
    })
    const state = useQueueStore.getState()
    expect(state.queueStatus).toBe(QueueStatus.Idle)
    expect(state.matchId).toBeNull()
  })
})
