import { expect, test } from './fixtures'
import { waitForGameReady, waitForSocketConnected } from './helpers'

// A player who forfeits a game of three or more leaves it while the others
// play on. They land in the lobby and can create another room at once,
// instead of being held by (and sent back into) the game they left.

test.describe('Forfeit a game that goes on', () => {
  test('the player who forfeits can create a room right away', async ({ players }) => {
    const { p1, p2 } = players

    await p1.getByTestId('game-option-rootaccess').click()
    await p1.getByTestId('create-room-btn').click()
    await expect(p1).toHaveURL(/\/rooms\//)
    const code = await p1.getByTestId('room-code').textContent()

    await p2.getByTestId('join-code-input').fill(code!)
    await p2.getByTestId('join-btn').click()
    await expect(p2).toHaveURL(/\/rooms\//)
    await waitForSocketConnected(p2)

    // A bot takes the third seat, so the table goes on after one human leaves.
    await p1.getByTestId('toolbar-bot').click()
    await expect(p1.getByTestId('add-bot-select')).toBeVisible({ timeout: 5000 })
    await p1.getByTestId('add-bot-select').selectOption('easy')
    await p1.getByTestId('add-bot-btn').click()
    await expect(p1.getByTestId('player-count')).toContainText('3/', { timeout: 5000 })
    await p1.keyboard.press('Escape')

    await expect(p1.getByTestId('start-game-btn')).toBeEnabled({ timeout: 10_000 })
    await p1.getByTestId('start-game-btn').click()
    await expect(p1).toHaveURL(/\/game\//)
    await expect(p2).toHaveURL(/\/game\//, { timeout: 10_000 })
    await Promise.all([waitForGameReady(p1), waitForGameReady(p2)])

    // P2 forfeits and leaves; P1 and the bot play on.
    await p2.locator('button', { hasText: '← Lobby' }).click()
    await expect(p2.getByRole('dialog')).toBeVisible()
    await p2.getByTestId('confirm-surrender-btn').click()
    await expect(p2).toHaveURL('/', { timeout: 10_000 })
    await expect(p1).toHaveURL(/\/game\//)

    // The lobby does not offer the game back, and a new room opens.
    await expect(p2.getByTestId('create-room-btn')).toBeEnabled({ timeout: 10_000 })
    await p2.getByTestId('game-option-tictactoe').click()
    await p2.getByTestId('create-room-btn').click()
    await expect(p2).toHaveURL(/\/rooms\//, { timeout: 10_000 })
  })
})
