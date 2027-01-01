import { afterEach, describe, expect, it } from 'vitest'
import {
  allowedEmailSchema,
  auditLogSchema,
  dmConversationSchema,
  feedbackSchema,
  friendshipViewSchema,
  gameInfoSchema,
  gameSessionSchema,
  getDmHistoryResponseSchema,
  getDmUnreadCountResponseSchema,
  getGifConfigResponseSchema,
  getLeaderboardResponseSchema,
  getMeCapabilitiesResponseSchema,
  getRatingHistoryResponseSchema,
  getRoomMessagesResponseSchema,
  getRoomResponseSchema,
  listAchievementDefinitionsResponseSchema,
  listAchievementsResponseSchema,
  listFriendGamesResponseSchema,
  listNotificationsResponseSchema,
  listPlayerGameStatsResponseSchema,
  listPlayerMatchesResponseSchema,
  playerProfileSchema,
  playerReportSchema,
  playerSchema,
  playerSettingsSchema,
  playerStatsSchema,
  searchGifsResponseSchema,
  systemStatsSchema,
} from '@/lib/schema-generated.zod'
import { z } from '@/lib/zod'
import { installMockServer, resolveMock } from '../mockServer'

const API = '/api/v1'

// Every fixture route must satisfy the schema the app validates it with,
// otherwise the preview would show SchemaErrors instead of the page.
const CASES: [string, z.ZodTypeAny][] = [
  ['/auth/me/capabilities', getMeCapabilitiesResponseSchema],
  [`${API}/games`, z.array(gameInfoSchema)],
  [
    `${API}/rooms?limit=20&offset=0`,
    z.object({ items: z.array(getRoomResponseSchema), total: z.number() }),
  ],
  [`${API}/rooms/room-preview`, getRoomResponseSchema],
  [`${API}/rooms/room-preview/messages?limit=50`, getRoomMessagesResponseSchema],
  [`${API}/ratings/rootaccess/leaderboard?limit=20`, getLeaderboardResponseSchema],
  [`${API}/players/p-you/sessions`, z.array(gameSessionSchema)],
  [`${API}/players/p-you/notifications?include_read=false`, listNotificationsResponseSchema],
  [`${API}/players/p-you/dm/unread`, getDmUnreadCountResponseSchema],
  [`${API}/players/p-you/dm/conversations`, z.array(dmConversationSchema)],
  [`${API}/players/p-you/dm/p-ada`, getDmHistoryResponseSchema],
  [`${API}/dm/gifs/config`, getGifConfigResponseSchema],
  [`${API}/dm/gifs?q=&offset=0&lang=en`, searchGifsResponseSchema],
  [`${API}/players/p-you/friends`, z.array(friendshipViewSchema)],
  [`${API}/players/p-you/friends/pending`, z.array(friendshipViewSchema)],
  [`${API}/players/p-you/friend-games`, listFriendGamesResponseSchema],
  [`${API}/players/p-you/stats`, playerStatsSchema],
  [`${API}/players/p-you/stats/games`, listPlayerGameStatsResponseSchema],
  [`${API}/players/p-you/ratings/rootaccess/history?limit=50`, getRatingHistoryResponseSchema],
  [`${API}/players/p-you/profile`, playerProfileSchema],
  [`${API}/players/p-you/matches?limit=20&offset=0`, listPlayerMatchesResponseSchema],
  [`${API}/players/p-you/achievements`, listAchievementsResponseSchema],
  [`${API}/players/p-you/settings`, playerSettingsSchema],
  [`${API}/achievements/definitions`, listAchievementDefinitionsResponseSchema],
  [`${API}/admin/stats`, systemStatsSchema],
  [`${API}/admin/players`, z.array(playerSchema)],
  [`${API}/admin/allowed-emails`, z.array(allowedEmailSchema)],
  [`${API}/admin/audit-logs?limit=50`, z.array(auditLogSchema)],
  [`${API}/admin/reports?status=pending`, z.array(playerReportSchema)],
  [`${API}/admin/feedback?status=new`, z.array(feedbackSchema)],
  [`${API}/admin/feedback`, z.array(feedbackSchema)],
]

describe('page preview mock server', () => {
  it.each(CASES)('serves %s in the shape the app validates', (url, schema) => {
    const { status, body } = resolveMock('GET', url)
    expect(status).toBe(200)
    const parsed = schema.safeParse(body)
    expect(parsed.success, JSON.stringify(parsed.error?.issues)).toBe(true)
  })

  it('accepts writes and 404s unknown reads', () => {
    expect(resolveMock('POST', `${API}/rooms/room-preview/start`).status).toBe(200)
    expect(resolveMock('GET', `${API}/nope`).status).toBe(404)
  })

  describe('installed', () => {
    let restore: (() => void) | null = null
    afterEach(() => restore?.())

    it('answers fetch from fixtures and restores the real fetch', async () => {
      const real = window.fetch
      restore = installMockServer()
      const res = await fetch(`${API}/players/p-you/stats`)
      expect(await res.json()).toMatchObject({ player_id: 'p-you' })
      restore()
      restore = null
      expect(window.fetch).toBe(real)
    })
  })
})
