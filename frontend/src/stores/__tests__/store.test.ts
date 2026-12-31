import { beforeEach, describe, expect, it, vi } from 'vitest'

// Mock ws module before importing store
vi.mock('@/lib/ws', () => {
  class MockGatewaySocket {
    url: string
    connected = false
    closed = false
    subscribedRoom: string | null = null
    constructor(url: string) {
      this.url = url
    }
    connect() {
      this.connected = true
    }
    close() {
      this.closed = true
    }
    on() {
      return () => {}
    }
    subscribeRoom(roomId: string) {
      this.subscribedRoom = roomId
    }
    unsubscribeRoom() {
      this.subscribedRoom = null
    }
  }

  return { GatewaySocket: MockGatewaySocket }
})

// Mock skins to avoid DOM side effects
vi.mock('@/lib/skins', () => ({
  applySkin: vi.fn(),
  applyFontSize: vi.fn(),
  SkinId: { Obsidian: 'obsidian', Parchment: 'parchment' },
  FontSize: { Small: 'small', Medium: 'medium', Large: 'large' },
}))

import { DEFAULT_SETTINGS } from '@/lib/api'
import type { Player } from '@/lib/schema-generated.zod'
import { QueueStatus, useQueueStore } from '@/stores/queueStore'
import { useRoomStore } from '@/stores/roomStore'
import { useSettingsStore } from '@/stores/settingsStore'
import { useSocketStore } from '@/stores/socketStore'
import { useAppStore } from '@/stores/store'

beforeEach(() => {
  // Reset all stores to initial state
  useAppStore.setState({
    player: null,
    dmTarget: null,
  })
  useSocketStore.setState({
    gateway: null,
  })
  useRoomStore.setState({
    activeRoomId: null,
    isSpectator: false,
    spectatorCount: 0,
    presenceMap: {},
  })
  useQueueStore.setState({
    queueStatus: QueueStatus.Idle,
    queueJoinedAt: null,
    estimatedWaitSecs: null,
    matchId: null,
  })
  useSettingsStore.setState({
    settings: { ...DEFAULT_SETTINGS },
  })
})

// ---------------------------------------------------------------------------
// Player state
// ---------------------------------------------------------------------------

describe('setPlayer', () => {
  const alice: Player = {
    id: 'p1',
    username: 'Alice',
    avatar_url: 'https://example.com/alice.png',
    role: 'player',
    is_bot: false,
    created_at: '2025-01-01T00:00:00Z',
  }

  it('sets player', () => {
    useAppStore.getState().setPlayer(alice)
    expect(useAppStore.getState().player).toEqual(alice)
  })

  it('clears player with null', () => {
    useAppStore.getState().setPlayer(alice)
    useAppStore.getState().setPlayer(null)
    expect(useAppStore.getState().player).toBeNull()
  })
})

// ---------------------------------------------------------------------------
// Spectator state
// ---------------------------------------------------------------------------

describe('setIsSpectator', () => {
  it('sets spectator flag to true', () => {
    useRoomStore.getState().setIsSpectator(true)
    expect(useRoomStore.getState().isSpectator).toBe(true)
  })

  it('sets spectator flag to false', () => {
    useRoomStore.getState().setIsSpectator(true)
    useRoomStore.getState().setIsSpectator(false)
    expect(useRoomStore.getState().isSpectator).toBe(false)
  })
})

describe('setSpectatorCount', () => {
  it('sets spectator count', () => {
    useRoomStore.getState().setSpectatorCount(5)
    expect(useRoomStore.getState().spectatorCount).toBe(5)
  })

  it('resets to zero', () => {
    useRoomStore.getState().setSpectatorCount(5)
    useRoomStore.getState().setSpectatorCount(0)
    expect(useRoomStore.getState().spectatorCount).toBe(0)
  })
})

// ---------------------------------------------------------------------------
// Presence
// ---------------------------------------------------------------------------

describe('setPlayerPresence', () => {
  it('sets a player as online', () => {
    useRoomStore.getState().setPlayerPresence('p1', true)
    expect(useRoomStore.getState().presenceMap).toEqual({ p1: true })
  })

  it('sets a player as offline', () => {
    useRoomStore.getState().setPlayerPresence('p1', true)
    useRoomStore.getState().setPlayerPresence('p1', false)
    expect(useRoomStore.getState().presenceMap.p1).toBe(false)
  })

  it('tracks multiple players independently', () => {
    useRoomStore.getState().setPlayerPresence('p1', true)
    useRoomStore.getState().setPlayerPresence('p2', false)
    useRoomStore.getState().setPlayerPresence('p3', true)

    const map = useRoomStore.getState().presenceMap
    expect(map).toEqual({ p1: true, p2: false, p3: true })
  })
})

// ---------------------------------------------------------------------------
// Queue state machine
// ---------------------------------------------------------------------------

describe('queue state', () => {
  it('starts idle', () => {
    expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.Idle)
    expect(useQueueStore.getState().queueJoinedAt).toBeNull()
    expect(useQueueStore.getState().matchId).toBeNull()
  })

  it('setQueued transitions to Queued with timestamp', () => {
    const now = Date.now()
    useQueueStore.getState().setQueued(now)

    expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.Queued)
    expect(useQueueStore.getState().queueJoinedAt).toBe(now)
    expect(useQueueStore.getState().matchId).toBeNull()
  })

  it('setMatchFound transitions to MatchFound with matchId', () => {
    useQueueStore.getState().setQueued(Date.now())
    useQueueStore.getState().setMatchFound('match-123')

    expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.MatchFound)
    expect(useQueueStore.getState().matchId).toBe('match-123')
  })

  it('clearQueue resets to idle', () => {
    useQueueStore.getState().setQueued(Date.now())
    useQueueStore.getState().setMatchFound('match-123')
    useQueueStore.getState().clearQueue()

    expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.Idle)
    expect(useQueueStore.getState().queueJoinedAt).toBeNull()
    expect(useQueueStore.getState().matchId).toBeNull()
  })

  it('setQueued keeps the estimate when none is given, as on a re-queue', () => {
    useQueueStore.getState().setQueued(Date.now(), 45)
    useQueueStore.getState().setMatchFound('m1')
    useQueueStore.getState().setQueued(Date.now())
    expect(useQueueStore.getState().estimatedWaitSecs).toBe(45)

    useQueueStore.getState().setQueued(Date.now(), null)
    expect(useQueueStore.getState().estimatedWaitSecs).toBeNull()
  })

  it('clearQueue drops the estimate', () => {
    useQueueStore.getState().setQueued(Date.now(), 45)
    useQueueStore.getState().clearQueue()
    expect(useQueueStore.getState().estimatedWaitSecs).toBeNull()
  })

  it('setJoined enters the queue with the estimate from the join answer', () => {
    const epoch = useQueueStore.getState().queueEpoch
    useQueueStore.getState().setJoined(epoch, 1000, 30)
    expect(useQueueStore.getState()).toMatchObject({
      queueStatus: QueueStatus.Queued,
      queueJoinedAt: 1000,
      estimatedWaitSecs: 30,
      matchId: null,
    })
  })

  it('setJoined drops an answer that arrives after match_found', () => {
    // The matchmaker can pair the player between the enqueue and the HTTP
    // answer reaching the client; the late answer must not hide the proposal.
    const epoch = useQueueStore.getState().queueEpoch
    useQueueStore.getState().setMatchFound('m1')
    useQueueStore.getState().setJoined(epoch, Date.now(), 30)
    expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.MatchFound)
    expect(useQueueStore.getState().matchId).toBe('m1')
  })

  it('setJoined drops an answer that arrives after the game started', () => {
    const epoch = useQueueStore.getState().queueEpoch
    useQueueStore.getState().setMatchFound('m1')
    useQueueStore.getState().clearQueue() // match_ready
    useQueueStore.getState().setJoined(epoch, Date.now(), 30)
    expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.Idle)
  })

  it('setJoined replaces a stale match_found left from before the request', () => {
    useQueueStore.getState().setMatchFound('old')
    const epoch = useQueueStore.getState().queueEpoch
    useQueueStore.getState().setJoined(epoch, Date.now(), 30)
    expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.Queued)
    expect(useQueueStore.getState().matchId).toBeNull()
  })

  it('setQueued clears any previous matchId', () => {
    useQueueStore.getState().setMatchFound('old-match')
    useQueueStore.getState().setQueued(Date.now())
    expect(useQueueStore.getState().matchId).toBeNull()
  })

  it('syncStatus restores a proposal missed while offline', () => {
    useQueueStore.getState().setQueued(1000)
    const epoch = useQueueStore.getState().queueEpoch
    useQueueStore.getState().syncStatus(epoch, {
      status: 'match_found',
      match_id: 'm1',
      accepted: false,
      expires_in_secs: 20,
    })
    expect(useQueueStore.getState()).toMatchObject({
      queueStatus: QueueStatus.MatchFound,
      matchId: 'm1',
    })
  })

  it('syncStatus leaves the shown proposal alone', () => {
    useQueueStore.getState().setMatchFound('m1')
    const epoch = useQueueStore.getState().queueEpoch
    useQueueStore.getState().syncStatus(epoch, { status: 'match_found', match_id: 'm1' })
    expect(useQueueStore.getState().queueEpoch).toBe(epoch)
  })

  it('syncStatus shows the search with the server join time', () => {
    const epoch = useQueueStore.getState().queueEpoch
    useQueueStore.getState().syncStatus(epoch, {
      status: 'queued',
      joined_at: '2026-01-01T10:00:00Z',
    })
    expect(useQueueStore.getState()).toMatchObject({
      queueStatus: QueueStatus.Queued,
      queueJoinedAt: Date.parse('2026-01-01T10:00:00Z'),
      matchId: null,
    })
  })

  it('syncStatus caps a join time ahead of the local clock at now', () => {
    const epoch = useQueueStore.getState().queueEpoch
    const future = new Date(Date.now() + 60_000).toISOString()
    useQueueStore.getState().syncStatus(epoch, { status: 'queued', joined_at: future })
    expect(useQueueStore.getState().queueJoinedAt).toBeLessThanOrEqual(Date.now())
  })

  it('syncStatus keeps the epoch while already searching, so a join answer still applies', () => {
    const epoch = useQueueStore.getState().queueEpoch
    useQueueStore.getState().setQueued(5000)
    const queuedEpoch = useQueueStore.getState().queueEpoch
    useQueueStore.getState().syncStatus(queuedEpoch, {
      status: 'queued',
      joined_at: '2026-01-01T10:00:00Z',
    })
    expect(useQueueStore.getState().queueEpoch).toBe(queuedEpoch)
    expect(useQueueStore.getState().queueEpoch).not.toBe(epoch)
  })

  it('syncStatus entering the search keeps the epoch, so the own join answer still applies', () => {
    const epoch = useQueueStore.getState().queueEpoch
    useQueueStore.getState().syncStatus(epoch, {
      status: 'queued',
      joined_at: '2026-01-01T10:00:00Z',
    })
    useQueueStore.getState().setJoined(epoch, Date.now(), 42)
    expect(useQueueStore.getState()).toMatchObject({
      queueStatus: QueueStatus.Queued,
      estimatedWaitSecs: 42,
    })
  })

  it('syncStatus keeps the prompt while the proposal is resolving', () => {
    useQueueStore.getState().setMatchFound('m1')
    const epoch = useQueueStore.getState().queueEpoch
    useQueueStore.getState().syncStatus(epoch, { status: 'resolving' })
    expect(useQueueStore.getState()).toMatchObject({
      queueStatus: QueueStatus.MatchFound,
      matchId: 'm1',
      queueEpoch: epoch,
    })
  })

  it('syncStatus drops a proposal the server no longer has', () => {
    useQueueStore.getState().setMatchFound('m1')
    const epoch = useQueueStore.getState().queueEpoch
    useQueueStore.getState().syncStatus(epoch, { status: 'idle' })
    expect(useQueueStore.getState()).toMatchObject({
      queueStatus: QueueStatus.Idle,
      matchId: null,
    })
  })

  it('syncStatus drops a read that a queue event overtook', () => {
    const epoch = useQueueStore.getState().queueEpoch
    useQueueStore.getState().setMatchFound('m2')
    useQueueStore.getState().syncStatus(epoch, { status: 'idle' })
    expect(useQueueStore.getState()).toMatchObject({
      queueStatus: QueueStatus.MatchFound,
      matchId: 'm2',
    })
  })
})

// ---------------------------------------------------------------------------
// DM target
// ---------------------------------------------------------------------------

describe('setDmTarget', () => {
  it('sets a DM target', () => {
    useAppStore.getState().setDmTarget('p2')
    expect(useAppStore.getState().dmTarget).toBe('p2')
  })

  it('clears DM target with null', () => {
    useAppStore.getState().setDmTarget('p2')
    useAppStore.getState().setDmTarget(null)
    expect(useAppStore.getState().dmTarget).toBeNull()
  })
})

// ---------------------------------------------------------------------------
// Room socket (joinRoom / leaveRoom)
// ---------------------------------------------------------------------------

describe('joinRoom', () => {
  it('sets activeRoomId and subscribes on gateway', () => {
    // Connect gateway first so joinRoom can subscribe
    useSocketStore.getState().connectGateway('wss://example.com/ws/players/p1')
    useRoomStore.getState().joinRoom('room-1')

    expect(useRoomStore.getState().activeRoomId).toBe('room-1')
    const gw = useSocketStore.getState().gateway as unknown as { subscribedRoom: string | null }
    expect(gw.subscribedRoom).toBe('room-1')
  })

  it('resets spectator state when joining a room', () => {
    useRoomStore.setState({ isSpectator: true, spectatorCount: 5 })
    useSocketStore.getState().connectGateway('wss://example.com/ws/players/p1')
    useRoomStore.getState().joinRoom('room-1')

    expect(useRoomStore.getState().isSpectator).toBe(false)
    expect(useRoomStore.getState().spectatorCount).toBe(0)
  })

  it('resets presence map when joining a room', () => {
    useRoomStore.setState({ presenceMap: { p1: true } })
    useSocketStore.getState().connectGateway('wss://example.com/ws/players/p1')
    useRoomStore.getState().joinRoom('room-1')

    expect(useRoomStore.getState().presenceMap).toEqual({})
  })

  it('unsubscribes previous room when switching rooms', () => {
    useSocketStore.getState().connectGateway('wss://example.com/ws/players/p1')
    useRoomStore.getState().joinRoom('room-1')
    useRoomStore.getState().joinRoom('room-2')

    expect(useRoomStore.getState().activeRoomId).toBe('room-2')
    const gw = useSocketStore.getState().gateway as unknown as { subscribedRoom: string | null }
    expect(gw.subscribedRoom).toBe('room-2')
  })
})

describe('leaveRoom', () => {
  it('clears activeRoomId and unsubscribes from gateway', () => {
    useSocketStore.getState().connectGateway('wss://example.com/ws/players/p1')
    useRoomStore.getState().joinRoom('room-1')
    useRoomStore.getState().leaveRoom()

    expect(useRoomStore.getState().activeRoomId).toBeNull()
    const gw = useSocketStore.getState().gateway as unknown as { subscribedRoom: string | null }
    expect(gw.subscribedRoom).toBeNull()
  })

  it('resets spectator and presence state', () => {
    useRoomStore.setState({ isSpectator: true, spectatorCount: 3, presenceMap: { p1: true } })
    useSocketStore.getState().connectGateway('wss://example.com/ws/players/p1')
    useRoomStore.getState().joinRoom('room-1')
    useRoomStore.getState().leaveRoom()

    expect(useRoomStore.getState().isSpectator).toBe(false)
    expect(useRoomStore.getState().spectatorCount).toBe(0)
    expect(useRoomStore.getState().presenceMap).toEqual({})
  })

  it('does not close the gateway socket', () => {
    useSocketStore.getState().connectGateway('wss://example.com/ws/players/p1')
    useRoomStore.getState().joinRoom('room-1')
    useRoomStore.getState().leaveRoom()

    const gw = useSocketStore.getState().gateway as unknown as { closed: boolean }
    expect(gw.closed).toBe(false)
    expect(useSocketStore.getState().gateway).not.toBeNull()
  })
})

// ---------------------------------------------------------------------------
// Gateway socket
// ---------------------------------------------------------------------------

describe('connectGateway', () => {
  it('creates and connects a gateway socket', () => {
    useSocketStore.getState().connectGateway('wss://example.com/ws/players/p1')

    const gw = useSocketStore.getState().gateway as unknown as {
      connected: boolean
      url: string
    }
    expect(gw).not.toBeNull()
    expect(gw.connected).toBe(true)
    expect(gw.url).toBe('wss://example.com/ws/players/p1')
  })

  it('skips reconnect when URL is the same', () => {
    useSocketStore.getState().connectGateway('wss://example.com/ws/players/p1')
    const first = useSocketStore.getState().gateway

    useSocketStore.getState().connectGateway('wss://example.com/ws/players/p1')
    expect(useSocketStore.getState().gateway).toBe(first)
  })

  it('closes previous gateway socket when URL changes', () => {
    useSocketStore.getState().connectGateway('wss://example.com/ws/players/p1')
    const first = useSocketStore.getState().gateway as unknown as { closed: boolean }

    useSocketStore.getState().connectGateway('wss://example.com/ws/players/p2')
    expect(first.closed).toBe(true)
  })
})

describe('disconnectGateway', () => {
  it('closes and nulls the gateway socket', () => {
    useSocketStore.getState().connectGateway('wss://example.com/ws/players/p1')
    const gw = useSocketStore.getState().gateway as unknown as { closed: boolean }

    useSocketStore.getState().disconnectGateway()

    expect(gw.closed).toBe(true)
    expect(useSocketStore.getState().gateway).toBeNull()
  })

  it('is safe to call when no socket exists', () => {
    expect(() => useSocketStore.getState().disconnectGateway()).not.toThrow()
    expect(useSocketStore.getState().gateway).toBeNull()
  })
})

// ---------------------------------------------------------------------------
// QueueStatus constants
// ---------------------------------------------------------------------------

describe('QueueStatus', () => {
  it('has expected values', () => {
    expect(QueueStatus.Idle).toBe('idle')
    expect(QueueStatus.Queued).toBe('queued')
    expect(QueueStatus.MatchFound).toBe('match_found')
  })
})
