import type { PlayerRole, RoomView } from '@/lib/api'
import { request, validatedRequest } from '@/lib/api'
import type {
  AllowedEmail,
  Ban,
  DeadLetterActionRequest,
  GameSession,
  Player,
  PlayerReport,
  Room,
} from '@/lib/schema-generated.zod'
import {
  getAdminStatsResponseSchema,
  listAuditLogsResponseSchema,
  listDeadLettersResponseSchema,
} from '@/lib/schema-generated.zod'

export type {
  AuditLog,
  DeadLetter,
  DeadLetterActionRequest,
  DeadLetterService,
  SystemStats,
} from '@/lib/schema-generated.zod'

export interface AuditLogFilter {
  /** Player ID of the admin who acted. */
  actor?: string
  /** Exact target ID (player, ban, report, session, email...). */
  target?: string
  service?: string
  action?: string
  target_type?: string
  from?: string
  to?: string
  limit?: number
  offset?: number
}

export const admin = {
  // Emails
  listEmails: () => request<AllowedEmail[]>('/admin/allowed-emails'),
  addEmail: (email: string, role: PlayerRole = 'player') =>
    request<AllowedEmail>('/admin/allowed-emails', {
      method: 'POST',
      body: JSON.stringify({ email, role }),
    }),
  removeEmail: (email: string) =>
    request<void>(`/admin/allowed-emails/${encodeURIComponent(email)}`, {
      method: 'DELETE',
      body: JSON.stringify({}),
    }),

  // Players
  listPlayers: () => request<Player[]>('/admin/players'),
  // The reason is required and recorded in the audit log.
  setRole: (playerId: string, role: PlayerRole, reason: string) =>
    request<void>(`/admin/players/${playerId}/role`, {
      method: 'PUT',
      body: JSON.stringify({ role, reason }),
    }),

  // Reports
  listReports: (status?: string) =>
    request<PlayerReport[]>(
      `/admin/reports${status && status !== 'all' ? `?status=${status}` : ''}`,
    ),
  listPlayerReports: (playerId: string) =>
    request<PlayerReport[]>(`/admin/players/${playerId}/reports`),
  reviewReport: (reportId: string, resolution: string, banId?: string) =>
    request<void>(`/admin/reports/${reportId}/review`, {
      method: 'PUT',
      body: JSON.stringify({ resolution, ban_id: banId }),
    }),

  // Bans
  // Bans and unbans require a reason; it is recorded in the audit log.
  banPlayer: (playerId: string, reason: string, expiresAt?: string) =>
    request<Ban>(`/admin/players/${playerId}/ban`, {
      method: 'POST',
      body: JSON.stringify({ reason, expires_at: expiresAt }),
    }),
  liftBan: (banId: string, reason: string) =>
    request<void>(`/admin/bans/${banId}`, {
      method: 'DELETE',
      body: JSON.stringify({ reason }),
    }),
  listPlayerBans: (playerId: string) => request<Ban[]>(`/admin/players/${playerId}/bans`),

  // Stats (served by game-server)
  getStats: () => validatedRequest(getAdminStatsResponseSchema, '/admin/stats'),

  // Audit logs
  listAuditLogs: (filter?: AuditLogFilter) => {
    const params = new URLSearchParams()
    if (filter?.actor) params.set('actor', filter.actor)
    if (filter?.target) params.set('target', filter.target)
    if (filter?.service) params.set('service', filter.service)
    if (filter?.action) params.set('action', filter.action)
    if (filter?.target_type) params.set('target_type', filter.target_type)
    if (filter?.from) params.set('from', filter.from)
    if (filter?.to) params.set('to', filter.to)
    if (filter?.limit) params.set('limit', String(filter.limit))
    if (filter?.offset) params.set('offset', String(filter.offset))
    const qs = params.toString()
    return validatedRequest(listAuditLogsResponseSchema, `/admin/audit-logs${qs ? `?${qs}` : ''}`)
  },

  // Dead letters: failed Streams events and archived Asynq tasks of every
  // service. Replays and discards are audited.
  listDeadLetters: () => validatedRequest(listDeadLettersResponseSchema, '/admin/dead-letters'),
  replayDeadLetter: (ref: DeadLetterActionRequest) =>
    request<void>('/admin/dead-letters/replay', { method: 'POST', body: JSON.stringify(ref) }),
  discardDeadLetter: (ref: DeadLetterActionRequest) =>
    request<void>('/admin/dead-letters/discard', { method: 'POST', body: JSON.stringify(ref) }),

  // Broadcast
  sendBroadcast: (message: string, type: 'info' | 'warning' = 'info') =>
    request<void>('/admin/broadcast', {
      method: 'POST',
      body: JSON.stringify({ message, type }),
    }),

  // Rooms
  listRooms: () => request<{ items: Room[]; total: number }>('/rooms?limit=100&offset=0'),
  getRoom: (roomId: string) => request<RoomView>(`/rooms/${roomId}`),
  listPlayerSessions: (playerId: string) => request<GameSession[]>(`/players/${playerId}/sessions`),
  // Records an aborted, unrated result; the reason goes to the audit trail.
  forceEndSession: (sessionId: string, reason: string) =>
    request<void>(`/sessions/${sessionId}`, {
      method: 'DELETE',
      body: JSON.stringify({ reason }),
    }),
}
