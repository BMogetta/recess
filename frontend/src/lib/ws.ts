import type { Notification, RoomView } from './api'
import { onSigningStatus, refreshSessionResult } from './authRefresh'
import { getDeviceContextAttrs } from './device'
import type {
  GameSession,
  Gif,
  QuickReaction,
  SimultaneousCommitEvent,
  SimultaneousPhase,
} from './schema-generated.zod'
import { emitErrorLog } from './telemetry'

export type WsEventType =
  // Control acks (server → client)
  | 'room_subscribed'
  // Sent when the socket lost access to its room (left, or spectators off)
  | 'room_unsubscribed'
  // Game flow
  | 'game_started'
  | 'game_over'
  | 'move_applied'
  // A player committed a move in a simultaneous phase (no move content)
  | 'simultaneous_commit'
  | 'player_ready'
  | 'game_ready'
  | 'rematch_vote'
  | 'rematch_ready'
  // Room
  | 'player_joined'
  | 'player_left'
  | 'owner_changed'
  | 'room_closed'
  | 'setting_updated'
  | 'presence_update'
  | 'spectator_joined'
  | 'spectator_left'
  // Chat
  | 'chat_message'
  | 'chat_message_hidden'
  // Quick reactions during a game
  | 'quick_reaction'
  // Direct messages
  | 'dm_received'
  | 'dm_read'
  // Pause / resume
  | 'pause_vote_update'
  | 'session_suspended'
  | 'resume_vote_update'
  | 'session_resumed'
  // Matchmaking queue
  | 'queue_joined'
  | 'queue_left'
  | 'match_found'
  | 'match_cancelled'
  | 'match_ready'
  // Notifications
  | 'notification_received'
  // Admin broadcasts (fan-out from user-service via ws-gateway)
  | 'broadcast'
  // Synthetic client-side connection events
  | 'ws_connected'
  | 'ws_reconnecting'
  | 'ws_disconnected'
  | 'ws_too_many_tabs'

// --- Payload types -----------------------------------------------------------

/** Mirrors the MoveResult shape returned by the runtime on move/surrender/game_over. */
export interface WsPayloadMoveResult {
  session: GameSession
  state: { current_player_id: string; data: unknown }
  is_over: boolean
  result?: {
    status?: 'win' | 'draw' | 'cooperative'
    winner_id?: string
    /** Games with one loser and no single winner: every other player won. */
    loser_id?: string
    ended_by?: string
    /** Set only for cooperative games: the result every player shares. */
    team?: { outcome: 'victory' | 'defeat' | 'completed'; score: number; max_score: number }
  }
  /** Set when the new state is a simultaneous phase: who owes a move. */
  phase?: SimultaneousPhase
}

export interface WsPayloadPlayerReady {
  ready_players: string[]
  required: number
  all_ready: boolean
}

export interface WsPayloadGameReady {
  session_id: string
}

export interface WsPayloadGameStarted {
  session: { id: string }
}

export interface WsPayloadRematchVote {
  votes: number
  total_players: number
}

export interface WsPayloadRematchReady {
  room_id: string
}

// room_closed: ended_by is "admin" when a manager force-closed the session.
// Older servers sent no payload.
export interface WsPayloadRoomClosed {
  session_id?: string
  ended_by?: string
}

export interface WsPayloadOwnerChanged {
  owner_id: string
}

export interface WsPayloadSettingUpdated {
  key: string
  value: string
}

export interface WsPayloadPresenceUpdate {
  player_id: string
  online: boolean
}

export interface WsPayloadSpectatorCount {
  spectator_count: number
}

/** Chat message payload — note: uses message_id/timestamp, not id/created_at. */
export interface WsPayloadChatMessage {
  message_id: string
  room_id: string
  player_id: string
  content: string
  /** Set on a GIF message (content is then empty). */
  gif?: Gif
  reported: boolean
  hidden: boolean
  timestamp: string
}

export interface WsPayloadChatMessageHidden {
  message_id: string
}

export interface WsPayloadQueueJoined {
  /**
   * Sent when the server re-queued the player after a proposal fell through:
   * 'opponent_declined', 'opponent_timeout', 'opponent_left' (banned) or
   * 'match_start_failed'.
   */
  reason?: string
  match_id?: string
}

export interface WsPayloadQueueLeft {
  /**
   * 'declined' (own decline), 'queue_timeout' (waited past the max) or
   * 'banned' (platform ban).
   */
  reason: string
  match_id?: string
}

export interface WsPayloadMatchFound {
  match_id: string
  quality: number
  timeout: number
}

export interface WsPayloadMatchCancelled {
  match_id?: string
  /**
   * 'timeout', 'timeout_penalty', 'opponent_timeout', 'opponent_declined',
   * 'opponent_left', 'banned' or 'server_error'.
   */
  reason: string
}

export interface WsPayloadMatchReady {
  room_id: string
  session_id: string
}

export interface WsPayloadPlayerJoined extends RoomView {}

export interface WsPayloadPlayerLeft {
  player_id: string
}

export interface WsPayloadDMReceived {
  message_id: string
  from: string
  content: string
  /** Set on a GIF message (content is then empty). */
  gif?: Gif
  timestamp: string
}

export interface WsPayloadDMRead {
  message_id: string
}

export interface WsPayloadPauseVoteUpdate {
  votes: string[]
  required: number
}

export interface WsPayloadSessionSuspended {
  suspended_at: string
}

export interface WsPayloadResumeVoteUpdate {
  votes: string[]
  required: number
}

export interface WsPayloadSessionResumed {
  resumed_at: string
}

export interface WsPayloadNotificationReceived extends Notification {}

/** Admin broadcast — announcement sent by moderators to all online players. */
export interface WsPayloadBroadcast {
  message: string
  /** 'info' | 'warning' | 'error'; server-owned string, don't enum it here. */
  broadcast_type: string
}

export interface WsPayloadRoomSubscribed {
  room_id: string
  spectator: boolean
}

export interface WsPayloadRoomUnsubscribed {
  room_id: string
}

// --- Discriminated union -----------------------------------------------------

export type WsEvent =
  | { type: 'room_subscribed'; payload: WsPayloadRoomSubscribed }
  | { type: 'room_unsubscribed'; payload: WsPayloadRoomUnsubscribed }
  | { type: 'game_started'; payload: WsPayloadGameStarted }
  | { type: 'game_over'; payload: WsPayloadMoveResult }
  | { type: 'player_ready'; payload: WsPayloadPlayerReady }
  | { type: 'game_ready'; payload: WsPayloadGameReady }
  | { type: 'move_applied'; payload: WsPayloadMoveResult }
  | { type: 'simultaneous_commit'; payload: SimultaneousCommitEvent }
  | { type: 'rematch_vote'; payload: WsPayloadRematchVote }
  | { type: 'rematch_ready'; payload: WsPayloadRematchReady }
  | { type: 'owner_changed'; payload: WsPayloadOwnerChanged }
  | { type: 'room_closed'; payload: WsPayloadRoomClosed | null }
  | { type: 'player_joined'; payload: WsPayloadPlayerJoined }
  | { type: 'player_left'; payload: WsPayloadPlayerLeft }
  | { type: 'setting_updated'; payload: WsPayloadSettingUpdated }
  | { type: 'presence_update'; payload: WsPayloadPresenceUpdate }
  | { type: 'spectator_joined'; payload: WsPayloadSpectatorCount }
  | { type: 'spectator_left'; payload: WsPayloadSpectatorCount }
  | { type: 'chat_message'; payload: WsPayloadChatMessage }
  | { type: 'chat_message_hidden'; payload: WsPayloadChatMessageHidden }
  | { type: 'quick_reaction'; payload: QuickReaction }
  | { type: 'dm_received'; payload: WsPayloadDMReceived }
  | { type: 'dm_read'; payload: WsPayloadDMRead }
  | { type: 'pause_vote_update'; payload: WsPayloadPauseVoteUpdate }
  | { type: 'session_suspended'; payload: WsPayloadSessionSuspended }
  | { type: 'resume_vote_update'; payload: WsPayloadResumeVoteUpdate }
  | { type: 'session_resumed'; payload: WsPayloadSessionResumed }
  | { type: 'queue_joined'; payload: WsPayloadQueueJoined }
  | { type: 'queue_left'; payload: WsPayloadQueueLeft }
  | { type: 'match_found'; payload: WsPayloadMatchFound }
  | { type: 'match_cancelled'; payload: WsPayloadMatchCancelled }
  | { type: 'match_ready'; payload: WsPayloadMatchReady }
  | { type: 'notification_received'; payload: WsPayloadNotificationReceived }
  | { type: 'broadcast'; payload: WsPayloadBroadcast }
  | { type: 'ws_connected'; payload: null }
  | { type: 'ws_reconnecting'; payload: null }
  | { type: 'ws_disconnected'; payload: null }
  | { type: 'ws_too_many_tabs'; payload: null }

type Handler = (event: WsEvent) => void

type SyntheticEventType =
  'ws_connected' | 'ws_reconnecting' | 'ws_disconnected' | 'ws_too_many_tabs'

/**
 * Close codes the client acts on. 4001, 4003 and 1012 must match ws-gateway's
 * constants in shared/ws (table in docs/security.md, "WebSocket Gateway").
 */
export const WsCloseCode = {
  /** The socket's access token reached its exp: refresh and reconnect. */
  TokenExpired: 4001,
  /** The session family was revoked (logout, refresh reuse, role change, ban). */
  SessionRevoked: 4003,
  /**
   * RFC 6455 Service Restart: the gateway replica is shutting down and spreads
   * these closes over a short window. The session is fine: reconnect after a
   * short random delay (another replica answers) and resubscribe.
   */
  ServiceRestart: 1012,
  /**
   * RFC 6455 policy violation. ws-gateway does not send it today; a proxy
   * might, so it is handled like an expired token (bounded by
   * MAX_AUTH_RETRIES).
   */
  PolicyViolation: 1008,
} as const

// --- GatewaySocket -----------------------------------------------------------

/**
 * GatewaySocket is a unified WebSocket connection that replaces both the old
 * PlayerSocket and RoomSocket. It connects once at login to
 * /ws/players/{playerID} and dynamically subscribes/unsubscribes from room
 * channels via control messages sent to the ws-gateway.
 *
 * All events (player-scoped and room-scoped) arrive on this single connection.
 *
 * Lifecycle:
 * - 4001 / 1008 close: shared token refresh, then an immediate reconnect with
 *   no "reconnecting" event (the user should not notice a token rotation).
 *   A 503 signing_unavailable refresh keeps the session: the socket waits
 *   for authRefresh's background retries, then reconnects.
 * - 4003 close: the session is gone, so no reconnect; go to /login.
 * - 1012 close: the replica is draining for a restart. Reconnect after a
 *   short random delay, without a "reconnecting" event and without counting
 *   toward MAX_ATTEMPTS; onopen resubscribes the active room and
 *   ws_connected lets the game refetch its state.
 * - Any other close after open: counted exponential backoff with jitter.
 * - Close before open (failed handshake): browsers hide the HTTP status, so
 *   a plain GET to the same path reveals it. 401 refreshes, 403 (banned)
 *   stops, 429 (too many sockets for this player) backs off longer without
 *   counting toward MAX_ATTEMPTS, anything else is a normal retry.
 */
export class GatewaySocket {
  private ws: WebSocket | null = null
  private handlers = new Set<Handler>()
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null
  private closed = false
  private attemptCount = 0
  private tooManyCount = 0
  private authRetries = 0
  /** Unsubscribes the wait for the end of a signing outage, if any. */
  private stopSigningWait: (() => void) | null = null
  private static readonly MAX_ATTEMPTS = 10
  private static readonly MAX_BACKOFF_MS = 30_000
  private static readonly TOO_MANY_BASE_MS = 10_000
  private static readonly TOO_MANY_MAX_MS = 60_000
  private static readonly TOO_MANY_JITTER_MS = 2000
  /** Backoff delays are shortened by up to this share, at random. */
  private static readonly BACKOFF_JITTER = 0.3
  /** Delay before reconnecting after a 1012 close: MIN plus up to JITTER. */
  private static readonly RESTART_MIN_MS = 250
  private static readonly RESTART_JITTER_MS = 2000
  /** Refresh-and-reconnect rounds allowed without a successful open. */
  private static readonly MAX_AUTH_RETRIES = 2

  /** The room ID the gateway is currently subscribed to, if any. */
  private activeRoomId: string | null = null

  readonly url: string

  constructor(url: string) {
    this.url = url
  }

  connect() {
    if (this.ws || this.closed) return
    let opened = false
    const ws = new WebSocket(this.url)
    this.ws = ws

    ws.onopen = () => {
      opened = true
      this.attemptCount = 0
      this.tooManyCount = 0
      this.authRetries = 0
      this.emitSynthetic('ws_connected')
      // Re-subscribe to the room that was active before reconnect.
      if (this.activeRoomId) {
        this.send({ action: 'subscribe_room', room_id: this.activeRoomId })
      }
    }

    ws.onmessage = e => {
      let event: WsEvent
      try {
        event = JSON.parse(e.data)
      } catch {
        return // ignore malformed messages
      }
      // The gateway dropped this socket from the room: never re-subscribe it.
      if (event.type === 'room_unsubscribed' && event.payload?.room_id === this.activeRoomId) {
        this.activeRoomId = null
      }
      this.handlers.forEach(h => {
        h(event)
      })
    }

    ws.onclose = e => {
      if (this.ws === ws) this.ws = null
      if (this.closed) return
      if (e.code === WsCloseCode.SessionRevoked) {
        this.endSession()
        return
      }
      if (e.code === WsCloseCode.ServiceRestart) {
        this.scheduleRestartReconnect()
        return
      }
      if (e.code === WsCloseCode.TokenExpired || e.code === WsCloseCode.PolicyViolation) {
        void this.refreshAndReconnect()
        return
      }
      if (!opened) {
        void this.probeHandshake()
        return
      }
      this.scheduleReconnect()
    }
  }

  /**
   * The gateway replica is restarting. Every client it held gets this close
   * within a few seconds, so a random delay keeps them from reconnecting in
   * lockstep. A failed attempt afterwards falls into the normal paths.
   */
  private scheduleRestartReconnect() {
    const delay =
      GatewaySocket.RESTART_MIN_MS + Math.floor(Math.random() * GatewaySocket.RESTART_JITTER_MS)
    this.reconnectTimer = setTimeout(() => this.connect(), delay)
  }

  /** Counted exponential backoff with jitter; gives up after MAX_ATTEMPTS. */
  private scheduleReconnect() {
    this.attemptCount++
    if (this.attemptCount >= GatewaySocket.MAX_ATTEMPTS) {
      emitErrorLog('WebSocket connection lost after max retries', {
        'error.type': 'ws.disconnect',
        'ws.url': this.url,
        'ws.attempts': String(this.attemptCount),
        'ws.socket_type': 'gateway',
        ...getDeviceContextAttrs(),
      })
      this.emitSynthetic('ws_disconnected')
      return
    }
    this.emitSynthetic('ws_reconnecting')
    const base = Math.min(500 * 2 ** (this.attemptCount - 1), GatewaySocket.MAX_BACKOFF_MS)
    const delay = Math.round(base * (1 - GatewaySocket.BACKOFF_JITTER * Math.random()))
    this.reconnectTimer = setTimeout(() => this.connect(), delay)
  }

  /**
   * The player already holds as many sockets as the gateway allows (usually
   * many open tabs). Waiting longer is the only fix, so this never gives up
   * and never counts toward MAX_ATTEMPTS.
   */
  private scheduleTooManyTabs() {
    this.tooManyCount++
    this.emitSynthetic('ws_too_many_tabs')
    const base = Math.min(
      GatewaySocket.TOO_MANY_BASE_MS * 2 ** (this.tooManyCount - 1),
      GatewaySocket.TOO_MANY_MAX_MS,
    )
    const delay = base + Math.floor(Math.random() * GatewaySocket.TOO_MANY_JITTER_MS)
    this.reconnectTimer = setTimeout(() => this.connect(), delay)
  }

  private async probeHandshake() {
    let status = 0
    try {
      const res = await fetch(this.probeUrl(), { credentials: 'include' })
      status = res?.status ?? 0
    } catch {
      status = 0
    }
    if (this.closed) return
    if (status === 401) {
      await this.refreshAndReconnect()
      return
    }
    if (status === 403) {
      // Banned: reconnecting cannot succeed while the ban lasts.
      this.emitSynthetic('ws_disconnected')
      return
    }
    if (status === 429) {
      this.scheduleTooManyTabs()
      return
    }
    this.scheduleReconnect()
  }

  private async refreshAndReconnect() {
    this.authRetries++
    if (this.authRetries > GatewaySocket.MAX_AUTH_RETRIES) {
      this.endSession()
      return
    }
    const refreshed = await refreshSessionResult()
    if (this.closed) return
    if (refreshed === 'unavailable') {
      // Refresh cannot complete right now (signing outage, 5xx, network
      // error) but the session is intact: wait for authRefresh's background
      // retries instead of spending reconnect attempts.
      this.authRetries--
      this.waitForSigning()
      return
    }
    if (refreshed !== 'ok') {
      this.endSession()
      return
    }
    this.connect()
  }

  private waitForSigning() {
    this.stopSigningWait?.()
    this.emitSynthetic('ws_reconnecting')
    this.stopSigningWait = onSigningStatus(event => {
      if (event === 'unavailable') return
      this.stopSigningWait?.()
      this.stopSigningWait = null
      if (this.closed) return
      if (event === 'recovered') this.connect()
      else this.endSession()
    })
  }

  private endSession() {
    this.emitSynthetic('ws_disconnected')
    window.location.href = '/login'
  }

  /** The handshake URL over http(s), for reading the status a browser hides. */
  private probeUrl(): string {
    return this.url.replace(/^ws(s?):/, 'http$1:')
  }

  /** Subscribe to a room channel. Sends a control message to the server. */
  subscribeRoom(roomId: string) {
    this.activeRoomId = roomId
    this.send({ action: 'subscribe_room', room_id: roomId })
  }

  /** Unsubscribe from the current room channel. */
  unsubscribeRoom() {
    if (!this.activeRoomId) return
    this.send({ action: 'unsubscribe_room' })
    this.activeRoomId = null
  }

  on(handler: Handler): () => void {
    this.handlers.add(handler)
    return () => {
      this.handlers.delete(handler)
    }
  }

  close() {
    this.closed = true
    this.activeRoomId = null
    if (this.reconnectTimer) clearTimeout(this.reconnectTimer)
    this.stopSigningWait?.()
    this.stopSigningWait = null
    this.ws?.close()
    this.ws = null
  }

  private send(msg: Record<string, unknown>) {
    if (this.ws?.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(msg))
    }
  }

  private emitSynthetic(type: SyntheticEventType) {
    this.handlers.forEach(h => {
      h({ type, payload: null })
    })
  }
}
