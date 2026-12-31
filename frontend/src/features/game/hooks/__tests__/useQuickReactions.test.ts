import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook, waitFor } from '@testing-library/react'
import { createElement, type ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { QuickReaction } from '@/lib/schema-generated.zod'
import type { GatewaySocket, WsEvent } from '@/lib/ws'
import { REACTION_SHOW_MS } from '@/ui/reactions'
import { REACTION_COOLDOWN_MS, shouldShowReaction, useQuickReactions } from '../useQuickReactions'

// --- Mocks -------------------------------------------------------------------

const mockReact = vi.fn()
const mockMutes = vi.fn()
const mockBlocks = vi.fn()
const mockShowError = vi.fn()

vi.mock('@/lib/api/sessions', () => ({
  sessions: { react: (...args: unknown[]) => mockReact(...args) },
}))
vi.mock('@/features/room/api', () => ({
  mutes: { list: (...args: unknown[]) => mockMutes(...args) },
}))
vi.mock('@/features/friends/api', () => ({
  blocks: { list: (...args: unknown[]) => mockBlocks(...args) },
}))
vi.mock('@/ui/Toast', () => ({
  useToast: () => ({ showError: mockShowError }),
}))
vi.mock('@/utils/errors', () => ({
  catchToAppError: (e: unknown) => e,
}))

// --- Helpers -----------------------------------------------------------------

const SESSION = 'session-1'
const ME = 'me'
const PLAYERS = [
  { id: ME, username: 'me' },
  { id: 'alice', username: 'Alice' },
  { id: 'muted', username: 'Muted' },
  { id: 'blocked', username: 'Blocked' },
]

let seq = 0
function reaction(over: Partial<QuickReaction> = {}): QuickReaction {
  seq += 1
  return {
    reaction_id: `r-${seq}`,
    session_id: SESSION,
    player_id: 'alice',
    reaction: 'good_game',
    sent_at: '2026-12-31T12:00:00Z',
    ...over,
  }
}

function fakeGateway() {
  const listeners = new Set<(e: WsEvent) => void>()
  const gateway = {
    on: (fn: (e: WsEvent) => void) => {
      listeners.add(fn)
      return () => listeners.delete(fn)
    },
  } as unknown as GatewaySocket
  const emit = (r: QuickReaction) => {
    for (const fn of listeners) fn({ type: 'quick_reaction', payload: r })
  }
  return { gateway, emit }
}

// --- Tests -------------------------------------------------------------------

describe('shouldShowReaction', () => {
  const hidden = new Set(['muted'])

  it('shows other players once the lists are loaded', () => {
    expect(shouldShowReaction(reaction(), SESSION, ME, hidden)).toBe(true)
  })

  it('drops muted or blocked senders', () => {
    expect(shouldShowReaction(reaction({ player_id: 'muted' }), SESSION, ME, hidden)).toBe(false)
  })

  it('waits for the mute and block lists before showing others', () => {
    expect(shouldShowReaction(reaction(), SESSION, ME, null)).toBe(false)
  })

  it('always shows the viewer own reactions', () => {
    expect(shouldShowReaction(reaction({ player_id: ME }), SESSION, ME, null)).toBe(true)
  })

  it('drops reactions from another session', () => {
    expect(shouldShowReaction(reaction({ session_id: 'other' }), SESSION, ME, hidden)).toBe(false)
  })
})

describe('useQuickReactions', () => {
  let qc: QueryClient

  function wrapper({ children }: { children: ReactNode }) {
    return createElement(QueryClientProvider, { client: qc }, children)
  }

  beforeEach(() => {
    qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    mockReact.mockReset()
    mockShowError.mockReset()
    mockMutes.mockResolvedValue([{ muter_id: ME, muted_id: 'muted', created_at: '' }])
    mockBlocks.mockResolvedValue([
      { player_id: 'blocked', username: 'Blocked', avatar: {}, blocked_at: '' },
    ])
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  function render(gateway: GatewaySocket) {
    return renderHook(
      () => useQuickReactions({ sessionId: SESSION, gateway, localPlayerId: ME, players: PLAYERS }),
      { wrapper },
    )
  }

  async function ready(
    result: ReturnType<typeof render>['result'],
    emit: (r: QuickReaction) => void,
  ) {
    // The lists load asynchronously; a reaction from Alice shows once they did.
    await waitFor(() => {
      act(() => emit(reaction()))
      expect(result.current.shown.has('alice')).toBe(true)
    })
  }

  it('shows a reaction next to its sender and announces it', async () => {
    const { gateway, emit } = fakeGateway()
    const { result } = render(gateway)
    await ready(result, emit)

    act(() => emit(reaction({ reaction: 'oops' })))
    expect(result.current.shown.get('alice')?.kind).toBe('oops')
    expect(result.current.announcement?.text).toBe('Alice: Oops')
  })

  it('hides muted and blocked senders', async () => {
    const { gateway, emit } = fakeGateway()
    const { result } = render(gateway)
    await ready(result, emit)

    act(() => {
      emit(reaction({ player_id: 'muted' }))
      emit(reaction({ player_id: 'blocked' }))
    })
    expect(result.current.shown.has('muted')).toBe(false)
    expect(result.current.shown.has('blocked')).toBe(false)
  })

  it('clears a reaction after REACTION_SHOW_MS', async () => {
    const { gateway, emit } = fakeGateway()
    const { result } = render(gateway)
    await ready(result, emit)

    vi.useFakeTimers()
    act(() => emit(reaction()))
    act(() => vi.advanceTimersByTime(REACTION_SHOW_MS - 1))
    expect(result.current.shown.has('alice')).toBe(true)
    act(() => vi.advanceTimersByTime(1))
    expect(result.current.shown.has('alice')).toBe(false)
  })

  it('sends, shows its own reaction once and cools down', async () => {
    const { gateway, emit } = fakeGateway()
    const sent = reaction({ player_id: ME, reaction: 'thanks' })
    mockReact.mockResolvedValue(sent)
    const { result } = render(gateway)

    act(() => result.current.send('thanks'))
    expect(result.current.sendDisabled).toBe(true)
    await waitFor(() => expect(mockReact).toHaveBeenCalledWith(SESSION, 'thanks'))
    await waitFor(() => expect(result.current.shown.get(ME)?.kind).toBe('thanks'))
    const announced = result.current.announcement

    // The WS echo of the same reaction changes nothing.
    act(() => emit(sent))
    expect(result.current.announcement).toBe(announced)

    // A second pick during the cooldown is ignored.
    act(() => result.current.send('wow'))
    expect(mockReact).toHaveBeenCalledTimes(1)
    await waitFor(() => expect(result.current.sendDisabled).toBe(false), {
      timeout: REACTION_COOLDOWN_MS + 1000,
    })
  })

  it('shows an error toast when the send fails', async () => {
    const { gateway } = fakeGateway()
    mockReact.mockRejectedValue(new Error('rate_limited'))
    const { result } = render(gateway)

    act(() => result.current.send('wow'))
    await waitFor(() => expect(mockShowError).toHaveBeenCalled())
    expect(result.current.shown.has(ME)).toBe(false)
  })
})
