import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

// ---------------------------------------------------------------------------
// Bot helpers
// ---------------------------------------------------------------------------

// Creates a room with P1 only, adds a bot via the UI, and starts the game.
// Returns the room ID so callers can make API calls if needed.
async function setupAndStartGameWithBot(p1: Page, p1Id: string): Promise<string> {
  await p1.getByTestId('game-option-tictactoe').click()
  await p1.getByTestId('create-room-btn').click()
  await expect(p1).toHaveURL(/\/rooms\//)

  const roomId = p1.url().split('/rooms/')[1]

  // Force P1 (seat 0) to always go first so turn order is deterministic.
  await p1.request.put(`/api/v1/rooms/${roomId}/settings/first_mover_policy`, {
    data: { player_id: p1Id, value: 'fixed' },
  })

  // Open bot toolbar to add a bot via the UI.
  await p1.getByTestId('toolbar-bot').click()
  await expect(p1.getByTestId('add-bot-select')).toBeVisible({ timeout: 5000 })
  await p1.getByTestId('add-bot-select').selectOption('easy')
  await p1.getByTestId('add-bot-btn').click()

  // Wait for the bot to appear in the player list.
  await expect(p1.getByTestId('player-count')).toContainText('2/2', { timeout: 5000 })

  // Close bot popover if still open (room is now full so the button gets disabled).
  const backdrop = p1.locator('[class*="popoverBackdrop"]')
  if (await backdrop.isVisible().catch(() => false)) {
    await backdrop.click({ position: { x: 5, y: 5 } })
  }

  // Start the game.
  await expect(p1.getByTestId('start-game-btn')).toBeEnabled({ timeout: 5000 })
  await p1.getByTestId('start-game-btn').click()
  await expect(p1).toHaveURL(/\/game\//)

  return roomId
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

test.describe('Bot gameplay', () => {
  test('bot plays a full game against a human', async ({ singlePlayer }) => {
    const { p1, p1Id } = singlePlayer

    await setupAndStartGameWithBot(p1, p1Id)

    // P1 goes first (seat 0, fixed policy). Wait for "Your turn".
    await expect(p1.getByTestId('game-status')).toContainText('Your turn', { timeout: 10_000 })

    const status = p1.getByTestId('game-status')
    const gameOver = status.filter({ hasText: /You won|You lost|Draw/ })
    // Occupied cells are labelled "Cell N: X" / "Cell N: O", empty ones "Cell N".
    const filled = p1.locator('[data-cell][aria-label*=":"]')

    // Each P1 move is confirmed by the bot's reply on the board (or game over).
    // The status text alone is not enough: it can still read "Your turn" right
    // after the click, before the server has applied P1's move.
    async function waitForReply(filledBefore: number) {
      await expect(async () => {
        const over = (await gameOver.count()) > 0
        expect(over || (await filled.count()) >= filledBefore + 2).toBe(true)
      }).toPass({ timeout: 10_000 })
    }

    // P1 plays cell 0, then random empty cells until the game ends. The
    // outcome does not matter.
    await p1.locator('[data-cell="0"]').click()
    await waitForReply(0)

    while ((await gameOver.count()) === 0) {
      await expect(status).toContainText(/Your turn|You won|You lost|Draw/, { timeout: 10_000 })
      if ((await gameOver.count()) > 0) break
      const filledBefore = await filled.count()
      const empty = p1.locator('[data-cell]:not([aria-label*=":"]):enabled')
      if ((await empty.count()) === 0) break
      await empty.first().click()
      await waitForReply(filledBefore)
    }

    // Game should be over — any outcome is valid.
    await expect(p1.getByTestId('game-status')).toContainText(/You won|You lost|Draw/, {
      timeout: 10_000,
    })

    // Rematch button is visible — bot auto-votes so the rematch resolves immediately.
    // With a bot, both votes arrive and a new game starts directly (no lobby).
    await p1.getByTestId('rematch-btn').click()

    // Either we land back in the room lobby or directly in a new game.
    await expect(p1).toHaveURL(/\/(rooms|game)\//, { timeout: 15_000 })
  })

  test('bot can be removed and replaced before starting the game', async ({ singlePlayer }) => {
    const { p1, p1Id } = singlePlayer

    await p1.getByTestId('game-option-tictactoe').click()
    await p1.getByTestId('create-room-btn').click()
    await expect(p1).toHaveURL(/\/rooms\//)

    const roomId = p1.url().split('/rooms/')[1]

    await p1.request.put(`/api/v1/rooms/${roomId}/settings/first_mover_policy`, {
      data: { player_id: p1Id, value: 'fixed' },
    })

    // Open bot toolbar and add a bot.
    await p1.getByTestId('toolbar-bot').click()
    await expect(p1.getByTestId('add-bot-select')).toBeVisible({ timeout: 5000 })
    await p1.getByTestId('add-bot-select').selectOption('easy')
    await p1.getByTestId('add-bot-btn').click()
    await expect(p1.getByTestId('player-count')).toContainText('2/2', { timeout: 5000 })

    // Find and remove the bot using its remove button.
    const removeBtns = p1.locator('[data-testid^="remove-bot-btn-"]')
    await expect(removeBtns).toHaveCount(1, { timeout: 5000 })
    await removeBtns.first().click()

    // Room should be back to 1 player.
    await expect(p1.getByTestId('player-count')).toContainText('1/2', { timeout: 5000 })
    await expect(p1.getByTestId('start-game-btn')).toBeDisabled()

    // Open bot toolbar and add a new bot (hard difficulty).
    await p1.getByTestId('toolbar-bot').click()
    await expect(p1.getByTestId('add-bot-select')).toBeVisible({ timeout: 5000 })
    await p1.getByTestId('add-bot-select').selectOption('hard')
    await p1.getByTestId('add-bot-btn').click()
    await expect(p1.getByTestId('player-count')).toContainText('2/2', { timeout: 5000 })

    // Start the game.
    await expect(p1.getByTestId('start-game-btn')).toBeEnabled({ timeout: 5000 })
    await p1.getByTestId('start-game-btn').click()
    await expect(p1).toHaveURL(/\/game\//)

    // Verify the game is running — P1 gets first turn.
    await expect(p1.getByTestId('game-status')).toContainText('Your turn', { timeout: 10_000 })

    // P1 makes a move — bot should respond.
    await p1.locator('[data-cell="4"]').click()
    // After bot moves, it's P1's turn again.
    await expect(p1.getByTestId('game-status')).toContainText('Your turn', { timeout: 10_000 })
  })
})
