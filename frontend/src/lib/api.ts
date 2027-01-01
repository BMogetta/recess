// All types mirror the Go store models.

import { context, propagation, SpanKind, SpanStatusCode } from '@opentelemetry/api'
import { isDev } from '@/lib/env'
import { z } from '@/lib/zod'
import { refreshSessionResult, SIGNING_UNAVAILABLE } from './authRefresh'
import {
  Accent,
  AllowGameInvites,
  AnimationSpeed,
  ColorVision,
  CursorStyle,
  Density,
  EmojiSkinTone,
  FontFamily,
  FriendsEntry,
  HandCardSize,
  TablePerspective,
  TableStyle,
  UiSoundProfile,
} from './preferences'
import type {
  AvatarSpec,
  Player,
  PlayerSettingMap,
  Room,
  RoomPlayer,
  UpsertProfileRequest,
} from './schema-generated.zod'
import {
  type GetMeCapabilitiesResponse,
  gameSessionSchema,
  getMeCapabilitiesResponseSchema,
  getPlayerStatsResponseSchema,
  listAchievementDefinitionsResponseSchema,
  listAchievementsResponseSchema,
  listPlayerMatchesResponseSchema,
  playerProfileSchema,
  playerSettingsSchema,
} from './schema-generated.zod'
import { FontSize, SkinId } from './skins'
import { tracer } from './telemetry'
import { pathTemplate } from './telemetryScrub'

// =============================================================================
// CONSTANTS — avoids magic strings across the codebase.
// Pattern: const object + type alias from keyof typeof.
// Never use the string literals directly — always reference the const.
// =============================================================================

export const PlayerRole = {
  Player: 'player',
  Manager: 'manager',
  Owner: 'owner',
} as const
export type PlayerRole = (typeof PlayerRole)[keyof typeof PlayerRole]

export const RoomStatus = {
  Waiting: 'waiting',
  InProgress: 'in_progress',
  Finished: 'finished',
} as const
export type RoomStatus = (typeof RoomStatus)[keyof typeof RoomStatus]

export const SessionMode = {
  Casual: 'casual',
  Ranked: 'ranked',
} as const
export type SessionMode = (typeof SessionMode)[keyof typeof SessionMode]

export const ResultStatus = {
  Win: 'win',
  Draw: 'draw',
  Loss: 'loss',
  Cooperative: 'cooperative',
} as const
export type ResultStatus = (typeof ResultStatus)[keyof typeof ResultStatus]

export const NotificationType = {
  FriendRequest: 'friend_request',
  FriendRequestAccepted: 'friend_request_accepted',
  RoomInvitation: 'room_invitation',
  BanIssued: 'ban_issued',
  AchievementUnlocked: 'achievement_unlocked',
} as const
export type NotificationType = (typeof NotificationType)[keyof typeof NotificationType]

export const BanReason = {
  DeclineThreshold: 'decline_threshold',
  Moderator: 'moderator',
} as const
export type BanReason = (typeof BanReason)[keyof typeof BanReason]

export const AllowDMs = {
  Anyone: 'anyone',
  FriendsOnly: 'friends_only',
  Nobody: 'nobody',
} as const
export type AllowDMs = (typeof AllowDMs)[keyof typeof AllowDMs]

export const SettingType = {
  Select: 'select',
  Int: 'int',
} as const
export type SettingType = (typeof SettingType)[keyof typeof SettingType]

export const Language = {
  En: 'en',
  Es: 'es',
} as const
export type Language = (typeof Language)[keyof typeof Language]

// =============================================================================
// TYPES — re-exports from generated schemas
// =============================================================================

export type {
  AllowedEmail,
  Notification,
  Player,
  PlayerAchievement,
  PlayerProfile,
  PlayerSettingMap,
  PlayerSettings,
  Room,
  RoomPlayer,
} from './schema-generated.zod'

export interface RoomView {
  room: Room
  players: RoomPlayer[]
  // Key/value map of all settings for this room.
  // Always present — defaults are inserted when the room is created.
  settings: Record<string, string>
  // Live spectator count. Kept in sync by spectator_joined / spectator_left
  // WS events in Room.tsx; may be absent on initial HTTP fetch.
  spectator_count?: number
  // Present when room status is "in_progress" — the active game session ID.
  active_session_id?: string
}

// --- Notification payload subtypes (frontend-only cast targets) --------------

export interface NotificationPayloadFriendRequest {
  from_player_id: string
  from_username: string
}

export interface NotificationPayloadRoomInvitation {
  room_id: string
  room_code: string
  from_player_id: string
  from_username: string
}

export interface NotificationPayloadBanIssued {
  reason: BanReason
  expires_at?: string
}

/** Canonical application defaults — mirrors store.DefaultPlayerSettings(). */
export const DEFAULT_SETTINGS: Required<PlayerSettingMap> = {
  theme: SkinId.Obsidian,
  language: Language.En,
  reduce_motion: false,
  font_size: FontSize.Medium,
  font_family: FontFamily.House,
  accent: Accent.Default,
  density: Density.Comfortable,
  high_contrast: false,
  color_vision: ColorVision.Default,
  animation_speed: AnimationSpeed.Normal,
  friends_entry: FriendsEntry.Floating,
  hand_card_size: HandCardSize.Medium,
  table_perspective: TablePerspective.Flat,
  // Per card game id; a missing game keeps draw order.
  hand_sort: {},
  // Per game id, then setting key; a missing entry reads as the default in
  // lib/gameSettings.ts.
  game_settings: {},
  table_style: TableStyle.Material,
  cursor_style: CursorStyle.System,
  emoji_skin_tone: EmojiSkinTone.Default,
  // Only the bindings that differ from the defaults, keyed by action id.
  hotkeys: {},
  single_key_shortcuts: true,
  notify_dm: true,
  notify_game_invite: true,
  notify_friend_request: true,
  notify_sound: true,
  dnd_enabled: false,
  dnd_start: '22:00',
  dnd_end: '08:00',
  // Empty: the device's time zone.
  time_zone: '',
  mute_all: false,
  volume_master: 1.0,
  volume_sfx: 1.0,
  volume_ui: 1.0,
  volume_notifications: 1.0,
  volume_music: 1.0,
  ui_sound_profile: UiSoundProfile.Classic,
  // The first lobby music profile (lib/sfx/music/places.ts).
  lobby_music: 'tavern',
  show_move_hints: true,
  confirm_move: false,
  show_timer_warning: true,
  show_online_status: true,
  allow_dms: AllowDMs.Anyone,
  allow_game_invites: AllowGameInvites.Anyone,
}

// --- Lobby settings types ----------------------------------------------------

export type { GameInfo, LobbySetting } from './schema-generated.zod'

// --- HTTP client -------------------------------------------------------------

const BASE = '/api/v1'

/**
 * 401 bodies that a refresh can recover from: an expired access token, or a
 * revoked session family (the refresh then fails and the user signs in again).
 */
function isRefreshableAuthError(body: unknown): boolean {
  const error = (body as { error?: unknown } | null)?.error
  return error === 'token_expired' || error === 'session_revoked'
}

// ----------------------------------------------------------------------------
// Maintenance-mode notifier.
//
// When the backend maintenance middleware returns 503 {"error":"maintenance"}
// we fire a global toast so every mutation in the app gets consistent user
// feedback. The api.ts module can't depend on React context directly, so
// the ToastProvider registers itself via setMaintenanceHandler at mount.
//
// Debounced at 3s: a rapid-fire failing batch shouldn't stack toasts on top
// of the already-visible maintenance banner.
// ----------------------------------------------------------------------------

type MaintenanceHandler = () => void
let maintenanceHandler: MaintenanceHandler | null = null
let lastMaintenanceNotifyAt = 0
const MAINTENANCE_NOTIFY_DEBOUNCE_MS = 3000

export function setMaintenanceHandler(fn: MaintenanceHandler | null): void {
  maintenanceHandler = fn
}

function notifyMaintenance(): void {
  const now = Date.now()
  if (now - lastMaintenanceNotifyAt < MAINTENANCE_NOTIFY_DEBOUNCE_MS) return
  lastMaintenanceNotifyAt = now
  maintenanceHandler?.()
}

// ----------------------------------------------------------------------------
// Per-action rate limit notifier.
//
// A 429 {"error":"rate_limited"} comes from a per-player or per-admin budget
// on one write endpoint (Retry-After says when it refills). Only that action
// is refused, so the app stays where it is and shows a toast instead of the
// /rate-limited page, which is for the proxy's per-IP limit. Registered by
// the ToastProvider like the maintenance handler, debounced the same way.
// ----------------------------------------------------------------------------

type RateLimitHandler = (retryAfterSeconds: number | null) => void
let rateLimitHandler: RateLimitHandler | null = null
let lastRateLimitNotifyAt = 0

export function setRateLimitHandler(fn: RateLimitHandler | null): void {
  rateLimitHandler = fn
}

function notifyRateLimited(retryAfter: string | null): void {
  const now = Date.now()
  if (now - lastRateLimitNotifyAt < MAINTENANCE_NOTIFY_DEBOUNCE_MS) return
  lastRateLimitNotifyAt = now
  const secs = retryAfter === null ? Number.NaN : Number.parseInt(retryAfter, 10)
  rateLimitHandler?.(Number.isFinite(secs) && secs > 0 ? secs : null)
}

/** Resets the notifier debounce between unit tests. */
export function resetRateLimitNotifyForTests(): void {
  lastRateLimitNotifyAt = 0
}

/**
 * Header the backend uses to apply a retried write once (docs/api/contracts.md,
 * "Idempotency keys").
 */
export const IDEMPOTENCY_HEADER = 'Idempotency-Key'
const IDEMPOTENT_RETRY_DELAY_MS = 500
// A 409 in progress means the first attempt still runs: wait for it a few
// times (Retry-After, capped) before reporting an error.
const IDEMPOTENT_IN_PROGRESS_RETRIES = 4
const IDEMPOTENT_MAX_WAIT_MS = 2000

/** A random UUID v4. crypto.randomUUID needs a secure context, which a phone
 * on the LAN reaching a dev server over plain http does not have. */
function newIdempotencyKey(): string {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const b = crypto.getRandomValues(new Uint8Array(16))
  b[6] = (b[6] & 0x0f) | 0x40
  b[8] = (b[8] & 0x3f) | 0x80
  const hex = Array.from(b, x => x.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}

/**
 * Returns init with a fresh Idempotency-Key. Call it once per user action
 * (one click, one submit): request() reuses the same key on its own retries,
 * so the server applies the write at most once.
 */
export function withIdempotencyKey(init: RequestInit): RequestInit {
  return {
    ...init,
    headers: {
      ...(init.headers as Record<string, string> | undefined),
      [IDEMPOTENCY_HEADER]: newIdempotencyKey(),
    },
  }
}

const sleep = (ms: number) => new Promise(resolve => setTimeout(resolve, ms))

async function isInProgress(res: Response): Promise<boolean> {
  if (res.status !== 409) return false
  const body = await res
    .clone()
    .json()
    .catch(() => null)
  return body?.error === 'idempotency_key_in_progress'
}

function retryAfterMs(res: Response): number {
  const secs = Number(res.headers.get('Retry-After'))
  const ms = Number.isFinite(secs) && secs > 0 ? secs * 1000 : IDEMPOTENT_RETRY_DELAY_MS
  return Math.min(ms, IDEMPOTENT_MAX_WAIT_MS)
}

export async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const method = (init?.method ?? 'GET').toUpperCase()
  const url = BASE + path
  // The route template, never the concrete path: ids and query values stay
  // out of span names and attributes.
  const route = BASE + pathTemplate(path)

  return tracer.startActiveSpan(`${method} ${route}`, { kind: SpanKind.CLIENT }, async span => {
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      ...(init?.headers as Record<string, string>),
    }
    propagation.inject(context.active(), headers)

    const fetchOnce = () =>
      fetch(url, {
        ...init,
        headers,
        credentials: 'include',
      })

    // A write carrying an Idempotency-Key is safe to send twice: the server
    // replays the first answer. Retry it once, with the same key, when the
    // answer was lost.
    const idempotent = method !== 'GET' && IDEMPOTENCY_HEADER in headers
    // The gateway losing the answer (network error, 502, 504) gets one
    // retry; the server still running the first attempt (409 in progress)
    // gets a few, so the replayed result reaches the caller.
    const doFetch = async (): Promise<Response> => {
      if (!idempotent) return fetchOnce()
      let res: Response
      try {
        res = await fetchOnce()
      } catch (err) {
        if (init?.signal?.aborted) throw err
        await sleep(IDEMPOTENT_RETRY_DELAY_MS)
        res = await fetchOnce()
      }
      if (res.status === 502 || res.status === 504) {
        await sleep(IDEMPOTENT_RETRY_DELAY_MS)
        res = await fetchOnce()
      }
      for (let i = 0; i < IDEMPOTENT_IN_PROGRESS_RETRIES && (await isInProgress(res)); i++) {
        await sleep(retryAfterMs(res))
        res = await fetchOnce()
      }
      return res
    }

    try {
      let res = await doFetch()

      span.setAttributes({
        'http.method': method,
        'http.route': route,
        'http.status_code': res.status,
      })

      // On 401 token_expired or session_revoked, attempt a silent refresh then retry.
      if (res.status === 401) {
        const body = await res
          .clone()
          .json()
          .catch(() => null)
        if (isRefreshableAuthError(body)) {
          const refreshed = await refreshSessionResult({
            force: body?.error === 'session_revoked',
          })
          if (refreshed === 'ok') {
            res = await doFetch()
            span.setAttribute('http.status_code', res.status)
          } else if (refreshed === 'unavailable') {
            // Refresh cannot complete right now (signing outage, 5xx,
            // network error) but the session is intact: fail this call
            // without signing the player out. authRefresh retries in the
            // background and the app shows a notice meanwhile.
            span.setStatus({ code: SpanStatusCode.ERROR, message: SIGNING_UNAVAILABLE })
            span.end()
            throw new ApiError(503, SIGNING_UNAVAILABLE)
          } else {
            window.location.href = '/login'
            span.setStatus({ code: SpanStatusCode.ERROR, message: 'session expired' })
            span.end()
            throw new ApiError(401, 'Session expired')
          }
        }
      }

      if (!res.ok) {
        const body = await res.json().catch(() => ({}))
        span.setStatus({ code: SpanStatusCode.ERROR, message: `HTTP ${res.status}` })
        span.end()
        // Redirect to the dedicated page on the proxy's per-IP rate limit so
        // the user gets clear feedback. A per-action budget (rate_limited)
        // only refuses that action: toast it and stay. match-service also
        // answers 429 for a queue ban (repeated declines), user-service for
        // the feedback budget and chat-service when the app-wide GIF search
        // budget is spent; those are shown inline by their UI.
        if (res.status === 429 && body?.error === 'rate_limited') {
          notifyRateLimited(res.headers.get('Retry-After'))
        } else if (
          res.status === 429 &&
          body?.error !== 'queue ban active' &&
          body?.error !== 'feedback_rate_limited' &&
          body?.error !== 'gif_search_busy'
        ) {
          window.location.href = '/rate-limited'
        }

        // Maintenance mode gets a global toast so the user notices the
        // action was rejected even if the caller only renders an inline
        // error. The banner already tells them why; the toast confirms
        // "this click did not go through".
        if (res.status === 503 && body?.error === 'maintenance') {
          notifyMaintenance()
        }

        throw new ApiError(res.status, body.error ?? res.statusText)
      }

      span.setStatus({ code: SpanStatusCode.OK })
      span.end()

      if (res.status === 204 || res.headers.get('content-length') === '0') {
        return undefined as T
      }

      return res.json() as Promise<T>
    } catch (err) {
      if (!(err instanceof ApiError)) {
        span.setStatus({
          code: SpanStatusCode.ERROR,
          message: err instanceof Error ? err.message : 'fetch failed',
        })
        span.recordException(err as Error)
        span.end()
      }
      throw err
    }
  })
}

/**
 * Like request(), but validates the response body against a Zod schema.
 * The schema drives the return type — no separate generic needed.
 *
 * On validation failure:
 * - Dev/test: throws SchemaError with full Zod details (caught by e2e tests)
 * - Production: throws SchemaError with generic message (no internals leaked)
 */
export async function validatedRequest<T extends z.ZodTypeAny>(
  schema: T,
  path: string,
  init?: RequestInit,
): Promise<z.infer<T>> {
  return parseResponse(schema, await request<unknown>(path, init), path)
}

function parseResponse<T extends z.ZodTypeAny>(schema: T, data: unknown, path: string): z.infer<T> {
  const result = schema.safeParse(data)
  if (!result.success) {
    const details = isDev
      ? result.error.issues.map(i => `${i.path.join('.')}: ${i.message}`)
      : undefined
    const message = isDev
      ? `Response validation failed: ${path}`
      : 'Unexpected response from server'
    if (isDev) {
      console.error(`[SchemaError] ${path}`, result.error.issues)
    }
    throw new SchemaError(message, details)
  }
  return result.data
}

export class SchemaError extends Error {
  constructor(
    message: string,
    public details?: string[],
  ) {
    super(message)
    this.name = 'SchemaError'
  }
}

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}

// --- Auth --------------------------------------------------------------------
// These routes hit /auth/* outside the /api/v1 base path so they bypass
// the request() helper. Tracing is handled automatically by FetchInstrumentation.
// The GitHub login is a browser redirect and cannot be traced.

/**
 * GETs an auth-service route. An expired access token is refreshed once and
 * the request retried; any other failure throws ApiError without redirecting,
 * because these calls also run on public pages such as /login.
 */
async function authGet(path: string): Promise<unknown> {
  let res = await fetch(path, { credentials: 'include' })

  if (res.status === 401) {
    const body = await res
      .clone()
      .json()
      .catch(() => null)
    if (isRefreshableAuthError(body)) {
      const refreshed = await refreshSessionResult({ force: body?.error === 'session_revoked' })
      if (refreshed === 'ok') {
        res = await fetch(path, { credentials: 'include' })
      } else if (refreshed === 'unavailable') {
        throw new ApiError(503, SIGNING_UNAVAILABLE)
      }
    }
  }

  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new ApiError(res.status, body.error ?? res.statusText)
  }
  return res.json()
}

export const auth = {
  me: async (): Promise<Player> => (await authGet('/auth/me')) as Player,
  /** Server-computed capability flags (owner role plus live flags) for the caller. */
  capabilities: async (): Promise<GetMeCapabilitiesResponse> =>
    parseResponse(
      getMeCapabilitiesResponseSchema,
      await authGet('/auth/me/capabilities'),
      '/auth/me/capabilities',
    ),
  /**
   * Signs out and says whether it worked. Posted on the refresh cookie's
   * path so the browser sends that cookie too: auth-service falls back to it
   * when the access token no longer verifies (a rotated key). A 401 means
   * there was no session to end, which also counts as signed out; a network
   * error or a 5xx leaves the session in place.
   */
  logout: async (): Promise<boolean> => {
    try {
      const res = await fetch('/auth/refresh/logout', { method: 'POST', credentials: 'include' })
      return res.ok || res.status === 401
    } catch {
      return false
    }
  },
  loginUrl: '/auth/github',
}

// --- Players -----------------------------------------------------------------

export type { MatchHistoryEntry } from './schema-generated.zod'

export const players = {
  stats: (id: string) => validatedRequest(getPlayerStatsResponseSchema, `/players/${id}/stats`),
  sessions: (id: string) => validatedRequest(z.array(gameSessionSchema), `/players/${id}/sessions`),
  matches: (id: string, limit = 20, offset = 0) =>
    validatedRequest(
      listPlayerMatchesResponseSchema,
      `/players/${id}/matches?limit=${limit}&offset=${offset}`,
    ),
  profile: (id: string) => validatedRequest(playerProfileSchema, `/players/${id}/profile`),
  /** Replaces every editable profile field; omitted fields are cleared. */
  updateProfile: (id: string, body: UpsertProfileRequest) =>
    validatedRequest(playerProfileSchema, `/players/${id}/profile`, {
      method: 'PUT',
      body: JSON.stringify(body),
    }),
  updateAvatar: (id: string, spec: AvatarSpec) =>
    validatedRequest(playerProfileSchema, `/players/${id}/profile/avatar`, {
      method: 'PUT',
      body: JSON.stringify(spec),
    }),
  achievements: (id: string) =>
    validatedRequest(listAchievementsResponseSchema, `/players/${id}/achievements`),
}

export const achievements = {
  /** Static achievement metadata (i18n keys, thresholds, game scoping). */
  definitions: () =>
    validatedRequest(listAchievementDefinitionsResponseSchema, '/achievements/definitions'),
}

// --- Player settings ---------------------------------------------------------

export const playerSettings = {
  get: (playerId: string) =>
    validatedRequest(playerSettingsSchema, `/players/${playerId}/settings`),
  update: (playerId: string, settings: PlayerSettingMap) =>
    validatedRequest(playerSettingsSchema, `/players/${playerId}/settings`, {
      method: 'PUT',
      body: JSON.stringify(settings),
    }),
}

// --- Utilities ---------------------------------------------------------------

/**
 * Returns the WebSocket URL for a room.
 * Identity comes from the JWT cookie — no query params needed.
 * @param _playerId kept for caller compatibility; identity comes from JWT cookie.
 */
export function wsRoomUrl(roomId: string, _playerId?: string): string {
  const proto = window.location.protocol === 'https:' ? 'wss' : 'ws'
  return `${proto}://${window.location.host}/ws/rooms/${roomId}`
}

/**
 * Returns the WebSocket URL for the player's personal channel.
 * Connect once on login to receive queue, DM, and notification events.
 */
export function wsPlayerUrl(playerId: string): string {
  const proto = window.location.protocol === 'https:' ? 'wss' : 'ws'
  return `${proto}://${window.location.host}/ws/players/${encodeURIComponent(playerId)}`
}
