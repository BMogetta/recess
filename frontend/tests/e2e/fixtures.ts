/**
 * Custom Playwright fixtures for dynamic player pool.
 *
 * Usage in spec files:
 *
 *   import { test, expect } from './fixtures'
 *
 *   test('my test', async ({ players }) => {
 *     const { p1, p2, p1Id, p2Id, cleanup } = players
 *     // ... use p1, p2 as Page objects
 *   })
 *
 *   test('spectator test', async ({ playersWithSpectator }) => {
 *     const { p1, p2, p3, p1Id, p2Id, p3Id, cleanup } = playersWithSpectator
 *   })
 */
import { type BrowserContext, test as base, expect, type Page } from '@playwright/test'
import {
  ADMIN_RESERVED_INDEX,
  acquirePlayers,
  acquireSpecificPlayers,
  BAN_TARGET_RESERVED_INDEX,
  OWNER_RESERVED_INDEX,
  RANKED_RESERVED_INDICES,
  releasePlayers,
} from './player-pool'

export { expect }

// --- Cleanup helper ----------------------------------------------------------

export async function cleanupPlayer(page: Page, playerId: string) {
  // Reset all queue state (queue entry, bans, decline history).
  await page.request.delete(`/api/v1/queue/players/${playerId}/state`).catch(() => {})

  // Surrender any active sessions
  const sessRes = await page.request.get(`/api/v1/players/${playerId}/sessions`)
  if (sessRes.ok()) {
    const sessions: { id: string; room_id: string }[] = await sessRes.json()
    for (const session of sessions) {
      await page.request.post(`/api/v1/sessions/${session.id}/surrender`, {
        data: { player_id: playerId },
      })
      await page.request.post(`/api/v1/rooms/${session.room_id}/leave`, {
        data: { player_id: playerId },
      })
    }
  }
  // Leave any waiting rooms (no session yet, so not covered above). The list is
  // paginated and earlier tests leave many rooms behind, so a single page can
  // miss the player's room; the lobby then redirects the player into it.
  for (const roomId of await waitingRoomsOf(page, playerId)) {
    await page.request.post(`/api/v1/rooms/${roomId}/leave`, { data: {} })
  }
}

type WaitingRoomItem = { room: { id: string; status: string }; players: { id: string }[] }

// Collects every page before leaving anything: leaving shifts the offsets.
async function waitingRoomsOf(page: Page, playerId: string): Promise<string[]> {
  const pageSize = 100
  const roomIds: string[] = []
  for (let offset = 0; ; offset += pageSize) {
    const res = await page.request.get(`/api/v1/rooms?limit=${pageSize}&offset=${offset}`)
    if (!res.ok()) break
    const body: { items?: WaitingRoomItem[]; total?: number } = await res.json()
    const items = body.items ?? []
    for (const item of items) {
      if (item.room.status === 'waiting' && item.players.some(p => p.id === playerId)) {
        roomIds.push(item.room.id)
      }
    }
    if (items.length < pageSize || offset + pageSize >= (body.total ?? 0)) break
  }
  return roomIds
}

// --- Types ------------------------------------------------------------------

export interface Players2 {
  p1: Page
  p2: Page
  p1Ctx: BrowserContext
  p2Ctx: BrowserContext
  p1Id: string
  p2Id: string
}

export interface Players3 extends Players2 {
  p3: Page
  p3Ctx: BrowserContext
  p3Id: string
}

export interface BanTarget {
  id: string
}

export interface Players1 {
  p1: Page
  p1Ctx: BrowserContext
  p1Id: string
}

// --- Fixtures ---------------------------------------------------------------

export const test = base.extend<{
  players: Players2
  playersWithSpectator: Players3
  singlePlayer: Players1
  rankedPlayers: Players2
  adminPlayer: Players1
  ownerPlayer: Players1
  banTarget: BanTarget
}>({
  players: async ({ browser }, use, testInfo) => {
    const testId = `${testInfo.workerIndex}-${testInfo.testId}`
    const pool = acquirePlayers(2, testId)

    const p1Ctx = await browser.newContext({ storageState: pool[0].statePath })
    const p1 = await p1Ctx.newPage()
    p1.on('console', msg => console.log('P1:', msg.text()))
    p1.on('pageerror', err => console.log('P1 ERROR:', err.message))

    const p2Ctx = await browser.newContext({ storageState: pool[1].statePath })
    const p2 = await p2Ctx.newPage()
    p2.on('console', msg => console.log('P2:', msg.text()))
    p2.on('pageerror', err => console.log('P2 ERROR:', err.message))

    await Promise.all([cleanupPlayer(p1, pool[0].id), cleanupPlayer(p2, pool[1].id)])

    await p1.goto('/')
    await p2.goto('/')

    await use({
      p1,
      p2,
      p1Ctx,
      p2Ctx,
      p1Id: pool[0].id,
      p2Id: pool[1].id,
    })

    await p1Ctx.close().catch(() => {})
    await p2Ctx.close().catch(() => {})
    releasePlayers(pool, testId)
  },

  playersWithSpectator: async ({ browser }, use, testInfo) => {
    const testId = `${testInfo.workerIndex}-${testInfo.testId}`
    const pool = acquirePlayers(3, testId)

    const p1Ctx = await browser.newContext({ storageState: pool[0].statePath })
    const p1 = await p1Ctx.newPage()
    p1.on('console', msg => console.log('P1:', msg.text()))
    p1.on('pageerror', err => console.log('P1 ERROR:', err.message))

    const p2Ctx = await browser.newContext({ storageState: pool[1].statePath })
    const p2 = await p2Ctx.newPage()
    p2.on('console', msg => console.log('P2:', msg.text()))
    p2.on('pageerror', err => console.log('P2 ERROR:', err.message))

    const p3Ctx = await browser.newContext({ storageState: pool[2].statePath })
    const p3 = await p3Ctx.newPage()
    p3.on('console', msg => console.log('P3:', msg.text()))
    p3.on('pageerror', err => console.log('P3 ERROR:', err.message))

    await Promise.all([
      cleanupPlayer(p1, pool[0].id),
      cleanupPlayer(p2, pool[1].id),
      cleanupPlayer(p3, pool[2].id),
    ])

    await p1.goto('/')
    await p2.goto('/')
    await p3.goto('/')

    await use({
      p1,
      p2,
      p3,
      p1Ctx,
      p2Ctx,
      p3Ctx,
      p1Id: pool[0].id,
      p2Id: pool[1].id,
      p3Id: pool[2].id,
    })

    await p1Ctx.close().catch(() => {})
    await p2Ctx.close().catch(() => {})
    await p3Ctx.close().catch(() => {})
    releasePlayers(pool, testId)
  },

  /**
   * Dedicated 2-player slot for ranked matchmaking tests. Uses reserved pool
   * indices that no other fixture can hand out — prevents cross-spec
   * interference with the ranked queue/ticker.
   */
  rankedPlayers: async ({ browser }, use, testInfo) => {
    const testId = `${testInfo.workerIndex}-${testInfo.testId}`
    const pool = acquireSpecificPlayers(RANKED_RESERVED_INDICES, testId)

    const p1Ctx = await browser.newContext({ storageState: pool[0].statePath })
    const p1 = await p1Ctx.newPage()
    p1.on('console', msg => console.log('P1:', msg.text()))
    p1.on('pageerror', err => console.log('P1 ERROR:', err.message))

    const p2Ctx = await browser.newContext({ storageState: pool[1].statePath })
    const p2 = await p2Ctx.newPage()
    p2.on('console', msg => console.log('P2:', msg.text()))
    p2.on('pageerror', err => console.log('P2 ERROR:', err.message))

    await Promise.all([cleanupPlayer(p1, pool[0].id), cleanupPlayer(p2, pool[1].id)])

    await p1.goto('/')
    await p2.goto('/')

    await use({
      p1,
      p2,
      p1Ctx,
      p2Ctx,
      p1Id: pool[0].id,
      p2Id: pool[1].id,
    })

    await p1Ctx.close().catch(() => {})
    await p2Ctx.close().catch(() => {})
    releasePlayers(pool, testId)
  },

  /**
   * Dedicated admin (manager-role) player for admin panel tests.
   * seed-test promotes this pool slot to role='manager'.
   */
  adminPlayer: async ({ browser }, use, testInfo) => {
    const testId = `${testInfo.workerIndex}-${testInfo.testId}`
    const pool = acquireSpecificPlayers([ADMIN_RESERVED_INDEX], testId)

    const p1Ctx = await browser.newContext({ storageState: pool[0].statePath })
    const p1 = await p1Ctx.newPage()
    p1.on('console', msg => console.log('Admin:', msg.text()))
    p1.on('pageerror', err => console.log('Admin ERROR:', err.message))

    await cleanupPlayer(p1, pool[0].id)
    await p1.goto('/')

    await use({
      p1,
      p1Ctx,
      p1Id: pool[0].id,
    })

    await p1Ctx.close().catch(() => {})
    releasePlayers(pool, testId)
  },

  /**
   * Dedicated owner-role player for the devtools-for-admins flag test.
   * seed-test promotes this pool slot to role='owner'.
   */
  ownerPlayer: async ({ browser }, use, testInfo) => {
    const testId = `${testInfo.workerIndex}-${testInfo.testId}`
    const pool = acquireSpecificPlayers([OWNER_RESERVED_INDEX], testId)

    const p1Ctx = await browser.newContext({ storageState: pool[0].statePath })
    const p1 = await p1Ctx.newPage()
    p1.on('console', msg => console.log('Owner:', msg.text()))
    p1.on('pageerror', err => console.log('Owner ERROR:', err.message))

    await cleanupPlayer(p1, pool[0].id)
    await p1.goto('/')

    await use({
      p1,
      p1Ctx,
      p1Id: pool[0].id,
    })

    await p1Ctx.close().catch(() => {})
    releasePlayers(pool, testId)
  },

  /**
   * Reserved player for the admin ban test. No page is opened: the ban
   * revokes the player's sessions, so the slot is never logged in again.
   */
  // biome-ignore lint/correctness/noEmptyPattern: Playwright requires a destructuring pattern
  banTarget: async ({}, use, testInfo) => {
    const testId = `${testInfo.workerIndex}-${testInfo.testId}`
    const pool = acquireSpecificPlayers([BAN_TARGET_RESERVED_INDEX], testId)
    await use({ id: pool[0].id })
    releasePlayers(pool, testId)
  },

  singlePlayer: async ({ browser }, use, testInfo) => {
    const testId = `${testInfo.workerIndex}-${testInfo.testId}`
    const pool = acquirePlayers(1, testId)

    const p1Ctx = await browser.newContext({ storageState: pool[0].statePath })
    const p1 = await p1Ctx.newPage()
    p1.on('console', msg => console.log('P1:', msg.text()))
    p1.on('pageerror', err => console.log('P1 ERROR:', err.message))

    await cleanupPlayer(p1, pool[0].id)
    await p1.goto('/')

    await use({
      p1,
      p1Ctx,
      p1Id: pool[0].id,
    })

    await p1Ctx.close().catch(() => {})
    releasePlayers(pool, testId)
  },
})
