import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { renderHook } from '@testing-library/react'
import { createElement, type ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { keys } from '@/lib/queryClient'
import type { SimultaneousPhase } from '@/lib/schema-generated.zod'
import { type GameSession, gameSessionSchema } from '@/lib/schema-generated.zod'
import type { GatewaySocket, WsEvent, WsPayloadMoveResult } from '@/lib/ws'
import { expectKnownKeys, type KeyList, wireEvent } from '@/test/wireFixtures'
import gameOverWire from '../../../../../../services/game-server/internal/domain/runtime/testdata/ws/game_over.json' with {
  type: 'json',
}
import gameOverWinWire from '../../../../../../services/game-server/internal/domain/runtime/testdata/ws/game_over_win.json' with {
  type: 'json',
}
import moveAppliedWire from '../../../../../../services/game-server/internal/domain/runtime/testdata/ws/move_applied.json' with {
  type: 'json',
}
import { asSimultaneousPhase } from '../../simultaneous-phase'
import { asTeamResult, type TeamResult } from '../../team-result'
import { useGameSocket } from '../useGameSocket'

// --- Mocks -------------------------------------------------------------------

vi.mock('@/lib/turn-notifier', () => ({ notifyTurn: vi.fn() }))
vi.mock('@/lib/sfx/engine', () => ({ sfx: { play: vi.fn() } }))
vi.mock('@/stores/store', () => ({
  useAppStore: { getState: () => ({ player: { id: 'local-player' } }) },
}))

// --- Helpers -----------------------------------------------------------------

type OnHandler = (event: WsEvent) => void

function createMockSocket() {
  let handler: OnHandler | null = null
  return {
    on: vi.fn((h: OnHandler) => {
      handler = h
      return () => {
        handler = null
      }
    }),
    emit(event: WsEvent) {
      handler?.(event)
    },
  }
}

function createCallbacks() {
  return {
    pauseResume: {
      setPauseVoteUpdate: vi.fn(),
      setResumeVoteUpdate: vi.fn(),
      onSessionSuspended: vi.fn(),
      onSessionResumed: vi.fn(),
    },
    rematch: {
      onRematchVote: vi.fn(),
      onRematchReady: vi.fn(),
      onRematchGameStarted: vi.fn(),
    },
    onGameOver: vi.fn(),
    onRoomClosed: vi.fn(),
  }
}

function makeSession(moveCount: number): GameSession {
  const now = new Date().toISOString()
  return {
    id: 'session-1',
    room_id: 'room-1',
    game_id: 'tictactoe',
    mode: 'casual',
    move_count: moveCount,
    suspend_count: 0,
    ready_players: [],
    last_move_at: now,
    started_at: now,
  }
}

function makeMovePayload(moveCount: number, currentPlayerId = 'other-player') {
  return {
    session: makeSession(moveCount),
    state: { current_player_id: currentPlayerId, data: {} },
    is_over: false,
  }
}

function makeGameOverPayload(winnerId: string | undefined, isDraw: boolean) {
  return {
    session: makeSession(5),
    state: { current_player_id: '', data: {} },
    is_over: true,
    result: {
      winner_id: winnerId,
      status: isDraw ? ('draw' as const) : ('win' as const),
    },
  }
}

// Cache helper type — the hook writes is_over to the cache even though
// SessionCache doesn't declare it.
interface CacheWithIsOver {
  session: GameSession
  state: unknown
  is_over?: boolean
  result?: { winner_id?: string; is_draw?: boolean; team?: unknown } | null
}

// --- Tests -------------------------------------------------------------------

describe('useGameSocket', () => {
  let qc: QueryClient
  let gateway: ReturnType<typeof createMockSocket>
  let cbs: ReturnType<typeof createCallbacks>

  function wrapper({ children }: { children: ReactNode }) {
    return createElement(QueryClientProvider, { client: qc }, children)
  }

  beforeEach(() => {
    qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    gateway = createMockSocket()
    cbs = createCallbacks()
  })

  function seedCache(moveCount: number) {
    qc.setQueryData(keys.session('session-1'), {
      session: makeSession(moveCount),
      state: { current_player_id: 'p1', data: {} },
    })
  }

  function getCache() {
    return qc.getQueryData<CacheWithIsOver>(keys.session('session-1'))
  }

  function render() {
    return renderHook(
      () =>
        useGameSocket({
          sessionId: 'session-1',
          gateway: gateway as unknown as GatewaySocket,
          ...cbs,
        }),
      { wrapper },
    )
  }

  // --- Deduplication ---------------------------------------------------------

  it('applies move_applied when move_count is newer', () => {
    seedCache(2)

    render()
    gateway.emit({ type: 'move_applied', payload: makeMovePayload(3) })

    expect(getCache()?.session.move_count).toBe(3)
  })

  it('ignores move_applied when move_count is stale', () => {
    seedCache(5)

    render()
    gateway.emit({ type: 'move_applied', payload: makeMovePayload(3) })

    expect(getCache()?.session.move_count).toBe(5)
  })

  it('ignores move_applied when move_count is equal', () => {
    seedCache(4)

    render()
    gateway.emit({ type: 'move_applied', payload: makeMovePayload(4) })

    expect(getCache()?.session.move_count).toBe(4)
  })

  it('applies move_applied when cache is empty (first event)', () => {
    render()
    gateway.emit({ type: 'move_applied', payload: makeMovePayload(1) })

    expect(getCache()?.session.move_count).toBe(1)
  })

  // --- Simultaneous phases --------------------------------------------------

  const phase = {
    phase_id: 4,
    players: ['a', 'local-player'],
    committed: [],
    pending: ['a', 'local-player'],
  }

  it('keeps the phase of move_applied and turns a pending phase into a turn', async () => {
    const { notifyTurn } = await import('@/lib/turn-notifier')
    vi.mocked(notifyTurn).mockClear()
    seedCache(2)
    render()
    gateway.emit({
      type: 'move_applied',
      payload: { ...makeMovePayload(4, ''), phase },
    })
    expect(qc.getQueryData<{ phase?: unknown }>(keys.session('session-1'))?.phase).toEqual(phase)
    expect(notifyTurn).toHaveBeenCalled()
  })

  it('records who committed from simultaneous_commit, keeping the own move', () => {
    qc.setQueryData(keys.session('session-1'), {
      session: makeSession(4),
      state: { current_player_id: '', data: {} },
      phase: { ...phase, own_move: { pick: 1 } },
    })
    render()
    const next = { ...phase, committed: ['a'], pending: ['local-player'] }
    gateway.emit({
      type: 'simultaneous_commit',
      payload: { session_id: 'session-1', player_id: 'a', phase: next },
    })
    expect(qc.getQueryData<{ phase?: unknown }>(keys.session('session-1'))?.phase).toEqual({
      ...next,
      own_move: { pick: 1 },
    })
    // A commit of another phase or session changes nothing.
    gateway.emit({
      type: 'simultaneous_commit',
      payload: {
        session_id: 'session-1',
        player_id: 'a',
        phase: { ...next, phase_id: 9, pending: [] },
      },
    })
    gateway.emit({
      type: 'simultaneous_commit',
      payload: { session_id: 'other', player_id: 'a', phase: { ...next, pending: [] } },
    })
    expect(
      qc.getQueryData<{ phase?: { pending: string[] } }>(keys.session('session-1'))?.phase?.pending,
    ).toEqual(['local-player'])
  })

  // --- Other sessions --------------------------------------------------------

  it('ignores moves and game over of another session', () => {
    seedCache(2)

    render()
    const other = { ...makeSession(9), id: 'session-left-behind' }
    gateway.emit({ type: 'move_applied', payload: { ...makeMovePayload(9), session: other } })
    gateway.emit({
      type: 'game_over',
      payload: { ...makeGameOverPayload('winner-1', false), session: other },
    })

    expect(getCache()?.session.move_count).toBe(2)
    expect(getCache()?.is_over).toBeUndefined()
    expect(cbs.onGameOver).not.toHaveBeenCalled()
  })

  // --- game_over never deduplicated ------------------------------------------

  it('always applies game_over even when move_count is stale', () => {
    seedCache(10)

    render()
    gateway.emit({ type: 'game_over', payload: makeGameOverPayload('winner-1', false) })

    expect(getCache()?.is_over).toBe(true)
    expect(cbs.onGameOver).toHaveBeenCalledWith('winner-1', false, null, null)
  })

  it('handles game_over draw', () => {
    render()
    gateway.emit({ type: 'game_over', payload: makeGameOverPayload(undefined, true) })

    expect(cbs.onGameOver).toHaveBeenCalledWith(null, true, null, null)
  })

  it('passes the loser of a game with no single winner', () => {
    render()
    const payload = {
      ...makeGameOverPayload(undefined, false),
      result: { status: 'win' as const, loser_id: 'p3' },
    }
    gateway.emit({ type: 'game_over', payload })

    expect(cbs.onGameOver).toHaveBeenCalledWith(null, false, null, 'p3')
  })

  it('passes the team result of a cooperative game_over', () => {
    render()
    const team = { outcome: 'completed' as const, score: 18, max_score: 25 }
    const payload = {
      ...makeGameOverPayload(undefined, false),
      result: { status: 'cooperative' as const, team },
    }
    gateway.emit({ type: 'game_over', payload })

    expect(cbs.onGameOver).toHaveBeenCalledWith(null, false, team, null)
    expect(getCache()?.result?.team).toEqual(team)
  })

  // --- Event delegation ------------------------------------------------------

  it('delegates pause_vote_update', () => {
    render()
    gateway.emit({
      type: 'pause_vote_update',
      payload: { votes: ['p1'], required: 2 },
    })

    expect(cbs.pauseResume.setPauseVoteUpdate).toHaveBeenCalledWith(['p1'], 2)
  })

  it('delegates session_suspended', () => {
    render()
    gateway.emit({ type: 'session_suspended', payload: { suspended_at: new Date().toISOString() } })

    expect(cbs.pauseResume.onSessionSuspended).toHaveBeenCalled()
  })

  it('delegates resume_vote_update', () => {
    render()
    gateway.emit({
      type: 'resume_vote_update',
      payload: { votes: ['p1'], required: 2 },
    })

    expect(cbs.pauseResume.setResumeVoteUpdate).toHaveBeenCalledWith(['p1'], 2)
  })

  it('delegates session_resumed', () => {
    render()
    gateway.emit({ type: 'session_resumed', payload: { resumed_at: new Date().toISOString() } })

    expect(cbs.pauseResume.onSessionResumed).toHaveBeenCalled()
  })

  it('delegates rematch_vote', () => {
    render()
    gateway.emit({
      type: 'rematch_vote',
      payload: { votes: 1, total_players: 2 },
    })

    expect(cbs.rematch.onRematchVote).toHaveBeenCalledWith(1, 2)
  })

  it('delegates rematch_ready', () => {
    render()
    gateway.emit({
      type: 'rematch_ready',
      payload: { room_id: 'room-2' },
    })

    expect(cbs.rematch.onRematchReady).toHaveBeenCalledWith('room-2')
  })

  it('delegates game_started (rematch)', () => {
    render()
    gateway.emit({
      type: 'game_started',
      payload: { session: { id: 'session-2' } },
    })

    expect(cbs.rematch.onRematchGameStarted).toHaveBeenCalledWith('session-2')
  })

  // --- Room closed -----------------------------------------------------------

  it('reports an admin force-close through onRoomClosed', () => {
    render()
    gateway.emit({ type: 'room_closed', payload: { session_id: 'session-1', ended_by: 'admin' } })
    expect(cbs.onRoomClosed).toHaveBeenCalledWith('admin')
  })

  it('accepts room_closed without a payload', () => {
    render()
    gateway.emit({ type: 'room_closed', payload: null })
    expect(cbs.onRoomClosed).toHaveBeenCalledWith(null)
  })

  // --- Cleanup ---------------------------------------------------------------

  it('unsubscribes on unmount', () => {
    const { unmount } = render()
    unmount()

    // After unmount, emitting should not update cache.
    gateway.emit({ type: 'move_applied', payload: makeMovePayload(99) })
    expect(getCache()).toBeUndefined()
  })

  // --- Null sockets ----------------------------------------------------------

  it('handles null socket gracefully', () => {
    renderHook(
      () =>
        useGameSocket({
          sessionId: 'session-1',
          gateway: null,
          ...cbs,
        }),
      { wrapper },
    )
    // No error thrown.
  })
})

// --- Wire format ---------------------------------------------------------------

// The server's own encoding of these events, written by game-server's
// TestWSGolden. A field renamed there or in the frontend types fails here.

const MOVE_RESULT_KEYS: KeyList<WsPayloadMoveResult> = {
  session: true,
  state: true,
  is_over: true,
  result: true,
  phase: true,
}
const STATE_KEYS: KeyList<WsPayloadMoveResult['state']> = { current_player_id: true, data: true }
const RESULT_KEYS: KeyList<NonNullable<WsPayloadMoveResult['result']>> = {
  status: true,
  winner_id: true,
  loser_id: true,
  ended_by: true,
  team: true,
}
const TEAM_KEYS: KeyList<TeamResult> = { outcome: true, score: true, max_score: true }
const PHASE_KEYS: KeyList<SimultaneousPhase> = {
  phase_id: true,
  players: true,
  committed: true,
  pending: true,
  // Set by the client for its own commit; the server never sends it.
  own_move: true,
}

// The schema strips unknown keys, so the session keys are checked too.
const SESSION_KEYS: KeyList<GameSession> & { state: true } = {
  id: true,
  room_id: true,
  game_id: true,
  name: true,
  mode: true,
  move_count: true,
  suspend_count: true,
  suspended_at: true,
  suspended_reason: true,
  ready_players: true,
  turn_timeout_secs: true,
  last_move_at: true,
  started_at: true,
  finished_at: true,
  solo: true,
  // The server clears the raw state and sends it as null.
  state: true,
}

describe('useGameSocket with the server wire format', () => {
  function renderFor(sessionId: string) {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const gateway = createMockSocket()
    const cbs = createCallbacks()
    renderHook(
      () => useGameSocket({ sessionId, gateway: gateway as unknown as GatewaySocket, ...cbs }),
      {
        wrapper: ({ children }: { children: ReactNode }) =>
          createElement(QueryClientProvider, { client: qc }, children),
      },
    )
    return { qc, gateway, cbs }
  }

  it('reads move_applied: session, state and the simultaneous phase', () => {
    const event = wireEvent(moveAppliedWire, 'move_applied')
    const p = event.payload
    expectKnownKeys(p, MOVE_RESULT_KEYS, 'move_applied')
    expectKnownKeys(p.state, STATE_KEYS, 'move_applied.state')
    expectKnownKeys(p.phase, PHASE_KEYS, 'move_applied.phase')
    expectKnownKeys(p.session, SESSION_KEYS, 'move_applied.session')
    expect(gameSessionSchema.safeParse(p.session).success, 'session matches the schema').toBe(true)
    expect(asSimultaneousPhase(p.phase), 'phase matches the schema').not.toBeNull()

    const { qc, gateway } = renderFor(p.session.id)
    gateway.emit(event)
    const cache = qc.getQueryData<{ session: GameSession; phase?: unknown }>(
      keys.session(p.session.id),
    )
    expect(cache?.session.move_count).toBe(p.session.move_count)
    expect(cache?.phase).toEqual(p.phase)
  })

  it('reads game_over with a team result and reports it', () => {
    const event = wireEvent(gameOverWire, 'game_over')
    const p = event.payload
    expectKnownKeys(p, MOVE_RESULT_KEYS, 'game_over')
    expectKnownKeys(p.result, RESULT_KEYS, 'game_over.result')
    expectKnownKeys(p.result?.team, TEAM_KEYS, 'game_over.result.team')
    expectKnownKeys(p.session, SESSION_KEYS, 'game_over.session')
    expect(gameSessionSchema.safeParse(p.session).success, 'session matches the schema').toBe(true)
    expect(p.is_over).toBe(true)
    const team = asTeamResult(p.result?.team)
    expect(team, 'team result passes the guard').not.toBeNull()

    const { gateway, cbs } = renderFor(p.session.id)
    gateway.emit(event)
    expect(cbs.onGameOver).toHaveBeenCalledWith(null, false, team, null)
  })

  it('reads game_over with a winner and a loser and reports them', () => {
    const event = wireEvent(gameOverWinWire, 'game_over')
    const p = event.payload
    expectKnownKeys(p, MOVE_RESULT_KEYS, 'game_over')
    expectKnownKeys(p.result, RESULT_KEYS, 'game_over.result')
    expectKnownKeys(p.session, SESSION_KEYS, 'game_over.session')
    expect(p.result?.status).toBe('win')
    expect(p.result?.winner_id).toBeTypeOf('string')
    expect(p.result?.loser_id).toBeTypeOf('string')

    const { gateway, cbs } = renderFor(p.session.id)
    gateway.emit(event)
    expect(cbs.onGameOver).toHaveBeenCalledWith(
      p.result?.winner_id,
      false,
      null,
      p.result?.loser_id,
    )
  })
})
