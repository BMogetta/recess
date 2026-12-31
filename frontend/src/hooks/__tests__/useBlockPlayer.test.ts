import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook, waitFor } from '@testing-library/react'
import { createElement, type ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { BlockedPlayer } from '@/features/friends/api'
import { i18n } from '@/lib/i18n'
import { defaultAvatarSpec } from '@/ui/avatar'
import { useBlockPlayer } from '../useBlockPlayer'

const mockBlock = vi.fn()
const mockUnblock = vi.fn()
const mockList = vi.fn()
const mockShowInfo = vi.fn()
const mockShowError = vi.fn()

// What user-service has stored. A successful block or unblock call changes
// it, as the real endpoints do, so refetches after a mutation see the change.
let server: BlockedPlayer[] = []
// Server-side usernames; the stored row carries its avatar spec.
const NAMES: Record<string, string> = { 'target-1': 'bob', 'target-2': 'carol' }
const row = (id: string, username: string): BlockedPlayer => ({
  player_id: id,
  username,
  avatar: defaultAvatarSpec(id),
  blocked_at: '2026-12-01T00:00:00Z',
})

vi.mock('@/features/friends/api', () => ({
  blocks: {
    list: (...args: unknown[]) => mockList(...args),
    block: async (playerId: string, targetId: string) => {
      const res = await mockBlock(playerId, targetId)
      if (!server.some(b => b.player_id === targetId))
        server = [row(targetId, NAMES[targetId] ?? targetId), ...server]
      return res
    },
    unblock: async (playerId: string, targetId: string) => {
      const res = await mockUnblock(playerId, targetId)
      server = server.filter(b => b.player_id !== targetId)
      return res
    },
  },
}))

vi.mock('@/stores/store', () => ({
  useAppStore: (selector: (s: unknown) => unknown) =>
    selector({ player: { id: 'player-1', username: 'alice' } }),
}))

vi.mock('@/ui/Toast', () => ({
  useToast: () => ({ showInfo: mockShowInfo, showError: mockShowError }),
}))

let qc: QueryClient

function wrapper({ children }: { children: ReactNode }) {
  return createElement(QueryClientProvider, { client: qc }, children)
}

beforeEach(() => {
  vi.clearAllMocks()
  server = []
  mockList.mockImplementation(async () => [...server])
  qc = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
})

afterEach(async () => {
  await i18n.changeLanguage('en')
})

describe('useBlockPlayer', () => {
  it('shows the block and unblock toasts in the player language', async () => {
    await i18n.changeLanguage('es')
    mockBlock.mockResolvedValue({})
    mockUnblock.mockResolvedValue({})
    const { result } = renderHook(() => useBlockPlayer(), { wrapper })
    act(() => {
      result.current.block({ targetId: 'target-1', username: 'bob' })
    })
    await waitFor(() => expect(mockShowInfo).toHaveBeenCalledWith('Bloqueaste a bob.'))
    act(() => {
      result.current.unblock('target-1')
    })
    await waitFor(() => expect(mockShowInfo).toHaveBeenCalledWith('Desbloqueaste a bob.'))
  })

  it('starts with empty blocked list', () => {
    const { result } = renderHook(() => useBlockPlayer(), { wrapper })
    expect(result.current.blockedPlayers).toEqual([])
  })

  it('loads the block list from the server on a fresh cache (after a reload)', async () => {
    server = [row('target-1', 'bob'), row('target-2', 'carol')]
    const { result } = renderHook(() => useBlockPlayer(), { wrapper })
    await waitFor(() => expect(result.current.blockedPlayers).toHaveLength(2))
    expect(mockList).toHaveBeenCalledWith('player-1')
    expect(result.current.isBlocked('target-1')).toBe(true)
    expect(result.current.isBlocked('target-2')).toBe(true)
  })

  it('unblocks a player loaded from the server and refetches the list', async () => {
    server = [row('target-1', 'bob')]
    mockUnblock.mockResolvedValue(undefined)
    const { result } = renderHook(() => useBlockPlayer(), { wrapper })
    await waitFor(() => expect(result.current.isBlocked('target-1')).toBe(true))

    act(() => {
      result.current.unblock('target-1')
    })
    await waitFor(() => expect(result.current.isBlocked('target-1')).toBe(false))
    expect(mockShowInfo).toHaveBeenCalledWith('bob has been unblocked.')
    await waitFor(() => expect(mockList).toHaveBeenCalledTimes(2))
    expect(result.current.blockedPlayers).toEqual([])
  })

  it('isBlocked returns false for unknown player', () => {
    const { result } = renderHook(() => useBlockPlayer(), { wrapper })
    expect(result.current.isBlocked('other-id')).toBe(false)
  })

  it('block adds the player to the list and shows toast', async () => {
    mockBlock.mockResolvedValue({})
    const { result } = renderHook(() => useBlockPlayer(), { wrapper })

    act(() => {
      result.current.block({ targetId: 'target-1', username: 'bob' })
    })

    await waitFor(() => {
      expect(result.current.isBlocked('target-1')).toBe(true)
    })

    expect(mockBlock).toHaveBeenCalledWith('player-1', 'target-1')
    expect(mockShowInfo).toHaveBeenCalledWith('bob has been blocked.')
    expect(result.current.blockedPlayers).toHaveLength(1)
    // Then the refetch replaces the optimistic row with the stored one.
    await waitFor(() => expect(mockList).toHaveBeenCalledTimes(2))
    expect(result.current.blockedPlayers).toEqual([row('target-1', 'bob')])
  })

  it('block invalidates friends queries', async () => {
    mockBlock.mockResolvedValue({})
    const invalidateSpy = vi.spyOn(qc, 'invalidateQueries')
    const { result } = renderHook(() => useBlockPlayer(), { wrapper })

    act(() => {
      result.current.block({ targetId: 'target-2', username: 'carol' })
    })

    await waitFor(() => {
      expect(invalidateSpy).toHaveBeenCalled()
    })

    const calls = invalidateSpy.mock.calls.map(c => c[0])
    expect(calls).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ queryKey: ['friends', 'player-1'] }),
        expect.objectContaining({ queryKey: ['friends', 'player-1', 'pending'] }),
        expect.objectContaining({ queryKey: ['blocked', 'player-1'] }),
      ]),
    )
  })

  it('block does not duplicate on repeated block', async () => {
    mockBlock.mockResolvedValue({})
    const { result } = renderHook(() => useBlockPlayer(), { wrapper })

    act(() => {
      result.current.block({ targetId: 'target-1', username: 'bob' })
    })
    await waitFor(() => expect(result.current.isBlocked('target-1')).toBe(true))

    act(() => {
      result.current.block({ targetId: 'target-1', username: 'bob' })
    })
    await waitFor(() => expect(result.current.blockedPlayers).toHaveLength(1))
  })

  it('unblock removes the player from the list and shows toast', async () => {
    mockBlock.mockResolvedValue({})
    mockUnblock.mockResolvedValue(undefined)
    const { result } = renderHook(() => useBlockPlayer(), { wrapper })

    // Block first
    act(() => {
      result.current.block({ targetId: 'target-1', username: 'bob' })
    })
    await waitFor(() => expect(result.current.isBlocked('target-1')).toBe(true))

    // Unblock
    act(() => {
      result.current.unblock('target-1')
    })
    await waitFor(() => {
      expect(result.current.isBlocked('target-1')).toBe(false)
    })

    expect(mockUnblock).toHaveBeenCalledWith('player-1', 'target-1')
    expect(mockShowInfo).toHaveBeenCalledWith('bob has been unblocked.')
  })

  it('block error shows toast', async () => {
    mockBlock.mockRejectedValue(new Error('network fail'))
    const { result } = renderHook(() => useBlockPlayer(), { wrapper })

    act(() => {
      result.current.block({ targetId: 'target-1', username: 'bob' })
    })

    await waitFor(() => {
      expect(mockShowError).toHaveBeenCalled()
    })
  })

  it('unblock error shows toast', async () => {
    mockUnblock.mockRejectedValue(new Error('network fail'))
    const { result } = renderHook(() => useBlockPlayer(), { wrapper })

    act(() => {
      result.current.unblock('target-1')
    })

    await waitFor(() => {
      expect(mockShowError).toHaveBeenCalled()
    })
  })
})
