import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'
import { expectEventually, resetFlag, skipOutsideFirstShard, withFlag } from './flags'

test.beforeEach(skipOutsideFirstShard)

const FLAG = 'devtools-for-admins'

/**
 * The server-side half of the gate: auth-service combines the caller's role
 * with the flag. The panel itself cannot be checked here: test-mode builds
 * always render the development devtools, and production builds render the
 * admin panel only from this answer (unit tested in AdminDevtoolsGate).
 */
async function canSeeDevtools(page: Page): Promise<boolean | string> {
  const res = await page.request.get('/auth/me/capabilities')
  // A status instead of a boolean fails the assertion with something to read.
  if (res.status() !== 200) return `HTTP ${res.status()}`
  const body: { canSeeDevtools: boolean } = await res.json()
  return body.canSeeDevtools
}

test.describe('Feature flag devtools-for-admins', () => {
  test('grants devtools to owners only, and only while on', async ({
    singlePlayer,
    adminPlayer,
    ownerPlayer,
  }) => {
    const player = singlePlayer.p1
    const manager = adminPlayer.p1
    const owner = ownerPlayer.p1
    // The lobby renders once each session is checked (and refreshed if stale).
    for (const page of [player, manager, owner]) {
      await expect(page.getByTestId('game-option-tictactoe')).toBeVisible({ timeout: 15_000 })
    }

    // Seeded off: nobody gets devtools.
    await resetFlag(FLAG)
    await expectEventually(() => canSeeDevtools(owner), false)
    expect(await canSeeDevtools(manager)).toBe(false)
    expect(await canSeeDevtools(player)).toBe(false)

    await withFlag(FLAG, true, async () => {
      await expectEventually(() => canSeeDevtools(owner), true)
      expect(await canSeeDevtools(manager)).toBe(false)
      expect(await canSeeDevtools(player)).toBe(false)
    })

    await expectEventually(() => canSeeDevtools(owner), false)
  })
})
