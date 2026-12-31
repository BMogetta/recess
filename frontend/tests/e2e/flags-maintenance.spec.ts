import { randomUUID } from 'node:crypto'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'
import {
  expectAfterReload,
  expectEventually,
  FLAG_PROPAGATION_MS,
  resetFlag,
  skipOutsideFirstShard,
  withFlag,
} from './flags'

test.beforeEach(skipOutsideFirstShard)

const FLAG = 'maintenance-mode'

/**
 * A write that changes nothing whether it passes or not: leaving a room that
 * does not exist. Only the maintenance middleware answers it with 503.
 */
function harmlessWrite(page: Page) {
  return page.request.post(`/api/v1/rooms/${randomUUID()}/leave`, { data: {} })
}

async function writesBlocked(page: Page): Promise<boolean> {
  return (await harmlessWrite(page)).status() === 503
}

test.describe('Feature flag maintenance-mode', () => {
  test('blocks writes, keeps reads and shows the banner while on', async ({ singlePlayer }) => {
    const { p1 } = singlePlayer
    const banner = p1.getByTestId('system-banner')
    await resetFlag(FLAG)
    // The lobby renders once the session is checked (and refreshed if stale).
    await expect(p1.getByTestId('game-option-tictactoe')).toBeVisible({ timeout: 15_000 })
    await expectEventually(() => writesBlocked(p1), false)

    await withFlag(FLAG, true, async () => {
      await expectEventually(() => writesBlocked(p1), true)
      expect(await (await harmlessWrite(p1)).json()).toEqual({ error: 'maintenance' })

      const games = await p1.request.get('/api/v1/games')
      expect(games.ok()).toBe(true)

      await expectAfterReload(p1, async () => {
        await expect(banner).toBeVisible({ timeout: 10_000 })
        await expect(banner).toHaveAttribute('data-variant', 'maintenance')
      })
    })

    // Off again: writes pass and the open page drops the banner on its next
    // flag poll, before the next flag spec needs a working stack.
    await expectEventually(() => writesBlocked(p1), false)
    await expect(banner).toHaveCount(0, { timeout: FLAG_PROPAGATION_MS })
  })
})
