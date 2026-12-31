import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { GameSession } from '@/lib/schema-generated.zod'
import { useAppStore } from '@/stores/store'
import { Replay } from '../Replay'

const mockGetSession = vi.fn()

vi.mock('@/lib/api/sessions', () => ({
  sessions: {
    get: (...args: unknown[]) => mockGetSession(...args),
    events: () => Promise.resolve([]),
    history: () => Promise.resolve([]),
  },
}))

vi.mock('@/features/room/api', () => ({
  rooms: { get: () => Promise.resolve({ room: { id: 'room-1' }, players: [], settings: {} }) },
}))

function makeSession(overrides: Partial<GameSession> = {}): GameSession {
  const now = new Date().toISOString()
  return {
    id: 'session-1',
    room_id: 'room-1',
    game_id: 'tictactoe',
    mode: 'casual',
    move_count: 5,
    suspend_count: 0,
    ready_players: [],
    last_move_at: now,
    started_at: now,
    finished_at: now,
    ...overrides,
  }
}

function renderReplay() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <Replay sessionId='session-1' />
    </QueryClientProvider>,
  )
}

describe('Replay result badge', () => {
  beforeEach(() => {
    mockGetSession.mockReset()
    useAppStore.getState().setPlayer({
      id: 'p-you',
      username: 'mogwai',
      role: 'player',
      is_bot: false,
      created_at: new Date().toISOString(),
    })
  })

  it.each([
    ['victory', 'Victory'],
    ['defeat', 'Defeat'],
    ['completed', 'Run complete'],
  ] as const)('uses solo wording for a solo %s', async (outcome, label) => {
    mockGetSession.mockResolvedValue({
      session: makeSession({ solo: true }),
      state: {},
      result: { is_draw: false, team: { outcome, score: 12, max_score: 25 } },
    })

    renderReplay()

    const badge = await screen.findByTestId('result-badge')
    expect(badge).toHaveTextContent(`12/25 · ${label}`)
    expect(badge).not.toHaveTextContent(/Team|Mission/)
  })

  it('keeps team wording for a cooperative table session', async () => {
    mockGetSession.mockResolvedValue({
      session: makeSession(),
      state: {},
      result: {
        is_draw: false,
        team: { outcome: 'victory', score: 25, max_score: 25 },
      },
    })

    renderReplay()

    expect(await screen.findByTestId('result-badge')).toHaveTextContent('25/25 · Team victory')
  })

  it.each([
    ['p-other', 'WIN', 'win'],
    ['p-you', 'LOSS', 'loss'],
  ] as const)('reads a one-loser result with loser %s', async (loser, label, data) => {
    mockGetSession.mockResolvedValue({
      session: makeSession({ game_id: 'bureaucracy' }),
      state: {},
      result: { is_draw: false, loser_id: loser },
    })

    renderReplay()

    const badge = await screen.findByTestId('result-badge')
    expect(badge).toHaveTextContent(label)
    expect(badge).toHaveAttribute('data-result', data)
  })
})
