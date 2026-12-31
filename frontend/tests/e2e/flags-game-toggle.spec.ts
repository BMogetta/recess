import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'
import {
  expectAfterReload,
  expectEventually,
  resetFlag,
  skipOutsideFirstShard,
  withFlag,
} from './flags'

test.beforeEach(skipOutsideFirstShard)

const FLAG = 'game-rootaccess-enabled'

async function rootAccessListed(page: Page): Promise<boolean> {
  const res = await page.request.get('/api/v1/games')
  if (!res.ok()) return false
  const games: { id: string }[] = await res.json()
  return games.some(g => g.id === 'rootaccess')
}

async function ticTacToeListed(page: Page): Promise<boolean> {
  const res = await page.request.get('/api/v1/games')
  if (!res.ok()) return false
  const games: { id: string }[] = await res.json()
  return games.some(g => g.id === 'tictactoe')
}

test.describe('Feature flag game-<id>-enabled', () => {
  test('hides a disabled game from the games list and the lobby', async ({ singlePlayer }) => {
    const { p1 } = singlePlayer
    const rootAccess = p1.getByTestId('game-option-rootaccess')
    const ticTacToe = p1.getByTestId('game-option-tictactoe')
    await resetFlag(FLAG)
    // The lobby renders once the session is checked (and refreshed if stale).
    await expect(ticTacToe).toBeVisible({ timeout: 15_000 })
    await expectEventually(() => rootAccessListed(p1), true)

    await withFlag(FLAG, false, async () => {
      await expectEventually(() => rootAccessListed(p1), false)
      expect(await ticTacToeListed(p1)).toBe(true)

      await expectAfterReload(p1, async () => {
        await expect(ticTacToe).toBeVisible({ timeout: 10_000 })
        await expect(rootAccess).toHaveCount(0, { timeout: 10_000 })
      })
    })

    // On again: the server lists it and the lobby shows it. The lobby reloads
    // because it refetches the list when its own flags change, which may
    // happen before game-server sees the flip.
    await expectEventually(() => rootAccessListed(p1), true)
    await expectAfterReload(p1, async () => {
      await expect(rootAccess).toBeVisible({ timeout: 10_000 })
    })
  })
})
