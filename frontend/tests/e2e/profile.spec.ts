import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'
import { playFullGame, setupAndStartGame } from './helpers'

/** Progress of one achievement (0 when the player has none yet). */
async function achievementProgress(page: Page, playerId: string, key: string): Promise<number> {
  const res = await page.request.get(`/api/v1/players/${playerId}/achievements`)
  expect(res.ok(), `achievements: HTTP ${res.status()}`).toBe(true)
  const list: { achievement_key: string; progress: number }[] = await res.json()
  return list.find(a => a.achievement_key === key)?.progress ?? 0
}

/** Total of the player's match history. */
async function matchTotal(page: Page, playerId: string): Promise<number> {
  const res = await page.request.get(`/api/v1/players/${playerId}/matches?limit=1&offset=0`)
  expect(res.ok(), `matches: HTTP ${res.status()}`).toBe(true)
  return ((await res.json()) as { total: number }).total
}

test.describe('Profile', () => {
  test('own profile shows username and stats', async ({ singlePlayer }) => {
    const { p1, p1Id } = singlePlayer

    await p1.goto(`/profile/${p1Id}`)

    // Username should be visible.
    await expect(p1.getByTestId('profile-username')).toBeVisible({ timeout: 10_000 })
    const username = await p1.getByTestId('profile-username').textContent()
    expect(username).toBeTruthy()

    // Stats bar should load.
    await expect(p1.getByTestId('stats-bar')).toBeVisible({ timeout: 10_000 })

    // Achievement grid should render.
    await expect(p1.getByTestId('achievement-grid')).toBeVisible({ timeout: 10_000 })
  })

  test('can view another player profile', async ({ players }) => {
    const { p1, p2Id } = players

    await p1.goto(`/profile/${p2Id}`)

    // Should show the other player's username.
    await expect(p1.getByTestId('profile-username')).toBeVisible({ timeout: 10_000 })

    // Block button should be visible (not own profile).
    await expect(p1.getByTestId('profile-block-btn')).toBeVisible({ timeout: 10_000 })
  })

  test('own profile does not show block button', async ({ singlePlayer }) => {
    const { p1, p1Id } = singlePlayer

    await p1.goto(`/profile/${p1Id}`)
    await expect(p1.getByTestId('profile-username')).toBeVisible({ timeout: 10_000 })

    // Block button should NOT be visible on own profile.
    await expect(p1.getByTestId('profile-block-btn')).not.toBeVisible()
  })

  test('a finished game shows in match history and unlocks achievements', async ({ players }) => {
    const { p1, p2, p1Id } = players

    // Pool players keep what earlier tests played, so the checks compare
    // with the state before this game instead of looking for any data.
    const [matchesBefore, playedBefore, wonBefore] = await Promise.all([
      matchTotal(p1, p1Id),
      achievementProgress(p1, p1Id, 'games_played'),
      achievementProgress(p1, p1Id, 'games_won'),
    ])

    await setupAndStartGame(p1, p2, p1Id)
    await playFullGame(p1, p2)
    await expect(p1.getByTestId('game-status')).toContainText('You won', { timeout: 10_000 })

    // Match history and achievements are written from the finished-session
    // event, a moment after the game ends.
    await expect
      .poll(() => matchTotal(p1, p1Id), { timeout: 15_000, message: 'match history total' })
      .toBeGreaterThan(matchesBefore)
    await expect
      .poll(() => achievementProgress(p1, p1Id, 'games_played'), {
        timeout: 15_000,
        message: 'games_played progress',
      })
      .toBeGreaterThan(playedBefore)
    await expect
      .poll(() => achievementProgress(p1, p1Id, 'games_won'), {
        timeout: 15_000,
        message: 'games_won progress',
      })
      .toBeGreaterThan(wonBefore)

    await p1.goto(`/profile/${p1Id}`)

    // The newest match row is this win.
    const row = p1.getByTestId('match-row-0')
    await expect(row).toBeVisible({ timeout: 10_000 })
    await expect(row).toContainText('tictactoe')
    await expect(row.locator('[data-outcome="win"]')).toBeVisible()

    // Both achievements the win counts toward are unlocked on the grid.
    await expect(p1.getByTestId('achievement-grid')).toBeVisible({ timeout: 10_000 })
    await expect(p1.getByTestId('achievement-games_played')).toHaveAttribute('data-unlocked', 'true')
    await expect(p1.getByTestId('achievement-games_won')).toHaveAttribute('data-unlocked', 'true')
  })
})
