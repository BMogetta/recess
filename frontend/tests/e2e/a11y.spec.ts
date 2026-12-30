import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import type { Page } from '@playwright/test'
import { expectNoNewA11yViolations } from './a11y'
import { expect, test } from './fixtures'
import { setupAndStartGame, setupRoom, waitForGameReady, waitForSocketConnected } from './helpers'
import { ADMIN_RESERVED_INDEX } from './player-pool'

const PLAYERS_FILE = path.join(path.dirname(fileURLToPath(import.meta.url)), '.players.json')

/**
 * Axe scans of the main pages and panels. Each test brings the UI to one
 * state and checks it for serious/critical WCAG 2.1 A/AA violations that are
 * not in a11y-baseline.json. See a11y.ts for how the baseline works.
 */

/** Lets entrance animations settle so axe sees final colors and positions. */
async function settle(page: Page) {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.waitForLoadState('networkidle').catch(() => {})
  await page.waitForTimeout(500)
}

async function gotoLobby(page: Page) {
  await page.goto('/')
  await expect(page.getByTestId('create-room-btn')).toBeVisible({ timeout: 10_000 })
}

test.describe('Accessibility', () => {
  test('login page', async ({ browser }, testInfo) => {
    const ctx = await browser.newContext()
    const page = await ctx.newPage()
    await page.goto('/login')
    await expect(page.getByRole('button').or(page.getByRole('link')).first()).toBeVisible()
    await settle(page)
    await expectNoNewA11yViolations(page, 'login', testInfo)
    await ctx.close()
  })

  test('lobby', async ({ singlePlayer }, testInfo) => {
    const { p1 } = singlePlayer
    await gotoLobby(p1)
    await settle(p1)
    await expectNoNewA11yViolations(p1, 'lobby', testInfo)
  })

  test('friends panel', async ({ singlePlayer }, testInfo) => {
    const { p1 } = singlePlayer
    await gotoLobby(p1)
    await p1.getByTestId('friends-btn').click()
    await expect(p1.getByTestId('friends-panel')).toBeVisible()
    await settle(p1)
    await expectNoNewA11yViolations(p1, 'friends-panel', testInfo, {
      include: '[data-testid="friends-panel"]',
    })
  })

  test('direct messages', async ({ players }, testInfo) => {
    const { p1, p2, p1Id, p2Id } = players
    // Seed a conversation so the thread view has content to check.
    const res = await p1.request.post(`/api/v1/players/${p2Id}/dm`, {
      data: { content: `a11y check ${Date.now()}` },
    })
    expect(res.ok()).toBe(true)

    await gotoLobby(p2)
    await p2.getByTestId('dm-envelope-btn').click()
    await expect(p2.getByTestId('dm-inbox-panel')).toBeVisible()
    await expect(p2.getByTestId(`dm-conversation-${p1Id}`)).toBeVisible({ timeout: 10_000 })
    await settle(p2)
    await expectNoNewA11yViolations(p2, 'dm-inbox', testInfo, {
      include: '[data-testid="dm-inbox-panel"]',
    })

    await p2.getByTestId(`dm-conversation-${p1Id}`).click()
    await expect(p2.getByTestId('dm-input')).toBeVisible({ timeout: 10_000 })
    await settle(p2)
    await expectNoNewA11yViolations(p2, 'dm-conversation', testInfo, {
      include: '[data-testid="dm-conversation-panel"]',
    })
  })

  test('notifications panel', async ({ singlePlayer }, testInfo) => {
    const { p1 } = singlePlayer
    await gotoLobby(p1)
    await p1.getByTestId('notifications-btn').click()
    await expect(p1.getByTestId('notifications-panel')).toBeVisible()
    await settle(p1)
    await expectNoNewA11yViolations(p1, 'notifications-panel', testInfo, {
      include: '[data-testid="notifications-panel"]',
    })
  })

  test('settings modal', async ({ singlePlayer }, testInfo) => {
    const { p1 } = singlePlayer
    await gotoLobby(p1)
    await p1.getByTestId('settings-btn').click()
    await expect(p1.getByTestId('settings-dialog')).toBeVisible()
    await settle(p1)
    await expectNoNewA11yViolations(p1, 'settings-dialog', testInfo, {
      include: '[data-testid="settings-dialog"]',
    })
  })

  // Profiles of the admin slot: it never plays games, so match history and
  // achievements are the same on every run and the baseline stays stable.
  test('own profile', async ({ adminPlayer }, testInfo) => {
    const { p1, p1Id } = adminPlayer
    await p1.goto(`/profile/${p1Id}`)
    await expect(p1.getByTestId('profile-username')).toBeVisible({ timeout: 10_000 })
    await expect(p1.getByTestId('achievement-grid')).toBeVisible({ timeout: 10_000 })
    await settle(p1)
    await expectNoNewA11yViolations(p1, 'profile-own', testInfo)
  })

  test('other player profile', async ({ singlePlayer }, testInfo) => {
    const { p1 } = singlePlayer
    const players = JSON.parse(fs.readFileSync(PLAYERS_FILE, 'utf-8'))
    const adminId: string = players[`player${ADMIN_RESERVED_INDEX}_id`]
    await p1.goto(`/profile/${adminId}`)
    await expect(p1.getByTestId('profile-block-btn')).toBeVisible({ timeout: 10_000 })
    await expect(p1.getByTestId('achievement-grid')).toBeVisible({ timeout: 10_000 })
    await settle(p1)
    await expectNoNewA11yViolations(p1, 'profile-other', testInfo)
  })

  test('room and room chat', async ({ players }, testInfo) => {
    const { p1, p2 } = players
    await setupRoom(p1, p2)
    await waitForSocketConnected(p1)
    await expect(p1.getByTestId('player-count')).toContainText('2/', { timeout: 10_000 })
    await settle(p1)
    await expectNoNewA11yViolations(p1, 'room', testInfo)

    // Wide screens dock the chat, so the scan above covers it. The stacked
    // layout opens it from the toolbar as a sheet; scan that too.
    await p1.setViewportSize({ width: 768, height: 1024 })
    await p1.getByTestId('toolbar-chat').click()
    await expect(p1.locator('input[placeholder="Message or /command..."]')).toBeVisible()
    await settle(p1)
    await expectNoNewA11yViolations(p1, 'room-chat', testInfo)
  })

  test('game view: tictactoe', async ({ players }, testInfo) => {
    const { p1, p2, p1Id } = players
    await setupAndStartGame(p1, p2, p1Id)
    await expect(p1.getByTestId('game-status')).toContainText('Your turn', { timeout: 10_000 })
    await settle(p1)
    await expectNoNewA11yViolations(p1, 'game-tictactoe', testInfo)
  })

  test('game view: rootaccess', async ({ players }, testInfo) => {
    const { p1, p2 } = players
    await p1.getByTestId('game-option-rootaccess').click()
    await p1.getByTestId('create-room-btn').click()
    await expect(p1).toHaveURL(/\/rooms\//)
    const code = await p1.getByTestId('room-code').textContent()

    await p2.getByTestId('join-code-input').fill(code!)
    await p2.getByTestId('join-btn').click()
    await expect(p2).toHaveURL(/\/rooms\//)
    await waitForSocketConnected(p2)

    await expect(p1.getByTestId('start-game-btn')).toBeEnabled({ timeout: 10_000 })
    await p1.getByTestId('start-game-btn').click()
    await expect(p1).toHaveURL(/\/game\//)
    await waitForGameReady(p1)
    await settle(p1)
    await expectNoNewA11yViolations(p1, 'game-rootaccess', testInfo)
  })

  test('admin panel', async ({ adminPlayer }, testInfo) => {
    const { p1 } = adminPlayer
    await p1.goto('/admin')
    await expect(p1.getByTestId('admin-panel')).toBeVisible({ timeout: 10_000 })
    for (const tab of ['stats', 'players', 'bans', 'broadcast']) {
      await p1.getByTestId(`tab-${tab}`).click()
      await settle(p1)
      await expectNoNewA11yViolations(p1, `admin-${tab}`, testInfo)
    }
  })
})
