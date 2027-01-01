import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// Surrender while the active-game blocker holds a navigation (back button,
// logo click): the blocked navigation is reset, not resumed, and the page
// leaves with ignoreBlocker so the blocker does not reopen the modal.

const router = vi.hoisted(() => ({
  navigate: vi.fn(),
  blocker: {
    status: 'idle' as 'idle' | 'blocked',
    reset: vi.fn(),
    proceed: vi.fn(),
  },
}))

vi.mock('@tanstack/react-router', () => ({
  useBlocker: () => router.blocker,
  useNavigate: () => router.navigate,
}))

const leaveRoom = vi.hoisted(() => vi.fn())

vi.mock('@/stores/store', () => ({
  useAppStore: (selector: (s: unknown) => unknown) => selector({ player: { id: 'p1' } }),
}))
vi.mock('@/stores/roomStore', () => ({
  useRoomStore: (selector: (s: unknown) => unknown) =>
    selector({ leaveRoom, isSpectator: false, roomSocketStatus: 'connected' }),
}))
vi.mock('@/stores/socketStore', () => ({
  useSocketStore: (selector: (s: unknown) => unknown) => selector({ gateway: null }),
}))
vi.mock('@/stores/queueStore', () => ({
  useQueueStore: Object.assign(
    (selector: (s: unknown) => unknown) => selector({ setJoined: vi.fn() }),
    { getState: () => ({ queueEpoch: 0 }) },
  ),
}))

vi.mock('@/lib/api/sessions', () => ({
  sessions: { surrender: vi.fn(), move: vi.fn() },
}))
vi.mock('@/features/lobby/api', () => ({ queue: { join: vi.fn() } }))
vi.mock('@/games/registry', () => ({ GAME_RENDERERS: {}, GAME_SOUNDS: {} }))
vi.mock('@/lib/sfx', () => ({
  cuesOf: () => [],
  playSound: vi.fn(),
  sfx: { preload: vi.fn() },
}))
vi.mock('@/lib/turn-notifier', () => ({
  acquireWakeLock: vi.fn(),
  releaseWakeLock: vi.fn(),
  requestPermission: vi.fn(),
}))
vi.mock('@/ui/Toast', () => ({
  useToast: () => ({ showError: vi.fn(), showInfo: vi.fn() }),
}))

vi.mock('../hooks/useGameSession', () => ({
  useGameSession: () => ({
    session: {
      id: 's1',
      game_id: 'tictactoe',
      mode: 'casual',
      move_count: 3,
      turn_timeout_secs: 30,
      started_at: '2026-01-01T00:00:00Z',
      last_move_at: null,
      finished_at: null,
      suspended_at: null,
    },
    gameData: { current_player_id: 'p2', data: {} },
    phase: null,
    roomPlayers: [],
    loadError: null,
    retryLoad: vi.fn(),
    isFetching: false,
  }),
}))
vi.mock('../hooks/useGameSocket', () => ({ useGameSocket: vi.fn() }))
vi.mock('../hooks/usePauseResume', () => ({
  usePauseResume: () => ({
    isSuspended: false,
    setSuspended: vi.fn(),
    pauseVotes: [],
    resumeVotes: [],
    votedPause: false,
    votedResume: false,
  }),
}))
vi.mock('../hooks/useQuickReactions', () => ({
  useQuickReactions: () => ({ send: vi.fn(), shown: new Map(), announcement: null }),
}))
vi.mock('../hooks/useRematch', () => ({ useRematch: () => ({}) }))
vi.mock('../hooks/useRatingChange', () => ({ useRatingChange: () => null }))
vi.mock('../components/GameTopBar', () => ({
  GameTopBar: ({ onLobby }: { onLobby: () => void }) => (
    <button type='button' onClick={onLobby}>
      lobby
    </button>
  ),
}))
vi.mock('../components/NotepadButton', () => ({ NotepadButton: () => null }))

import { sessions } from '@/lib/api/sessions'
import { Game } from '../Game'

const surrender = sessions.surrender as ReturnType<typeof vi.fn>

function renderGame() {
  const qc = new QueryClient({ defaultOptions: { mutations: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <Game sessionId='s1' />
    </QueryClientProvider>,
  )
}

beforeEach(() => {
  router.navigate.mockReset()
  router.blocker.reset.mockReset()
  router.blocker.proceed.mockReset()
  router.blocker.status = 'idle'
  leaveRoom.mockReset()
  surrender.mockReset().mockResolvedValue(undefined)
})

afterEach(cleanup)

describe('Game surrender', () => {
  it('resets a blocked navigation and leaves ignoring the blocker', async () => {
    router.blocker.status = 'blocked'
    renderGame()

    // The blocked navigation opens the surrender modal on its own.
    fireEvent.click(screen.getByTestId('confirm-surrender-btn'))

    await waitFor(() => expect(router.navigate).toHaveBeenCalled())
    expect(surrender).toHaveBeenCalledWith('s1')
    expect(router.blocker.reset).toHaveBeenCalledTimes(1)
    expect(router.blocker.proceed).not.toHaveBeenCalled()
    expect(router.navigate).toHaveBeenCalledWith({ to: '/', ignoreBlocker: true })
    expect(router.blocker.reset.mock.invocationCallOrder[0]).toBeLessThan(
      router.navigate.mock.invocationCallOrder[0] ?? 0,
    )
    expect(leaveRoom).toHaveBeenCalled()
  })

  it('leaves ignoring the blocker when surrender starts from the top bar', async () => {
    renderGame()
    expect(screen.queryByTestId('confirm-surrender-btn')).toBeNull()

    fireEvent.click(screen.getByRole('button', { name: 'lobby' }))
    fireEvent.click(screen.getByTestId('confirm-surrender-btn'))

    // The game is still active (no game_over yet), so the blocker would
    // intercept a plain navigation.
    await waitFor(() => expect(router.navigate).toHaveBeenCalled())
    expect(router.navigate).toHaveBeenCalledWith({ to: '/', ignoreBlocker: true })
    expect(router.blocker.reset).not.toHaveBeenCalled()
  })
})
