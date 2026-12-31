import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'
import { waitForGameReady } from './helpers'

// One human plays a live Containment Protocol (cooperative) game with two
// bots until it ends. The human plays the oldest card of their hidden hand
// every turn without any clue, so most plays are voltage faults and the third
// fault ends the game, usually within 4 to 6 human turns. Bots pace each move
// at 1.2 to 1.8 s, so a round takes about 4 s.

const BOT_COUNT = 2
// Safety net that keeps the runtime bounded if the blind plays keep landing.
const MAX_HUMAN_TURNS = 20

/** Adds one bot through the room toolbar; the panel closes after each add. */
async function addBot(p1: Page, expectedPlayers: number) {
  await p1.getByTestId('toolbar-bot').click()
  await expect(p1.getByTestId('add-bot-select')).toBeVisible({ timeout: 5000 })
  await p1.getByTestId('add-bot-select').selectOption('easy')
  await p1.getByTestId('add-bot-btn').click()
  await expect(p1.getByTestId('player-count')).toContainText(`${expectedPlayers}/5`, {
    timeout: 5000,
  })
  await expect(p1.getByTestId('add-bot-select')).toBeHidden({ timeout: 5000 })
}

test.describe('Containment Protocol cooperative game', () => {
  test('a human and bots play a live game to its end', async ({ singlePlayer }) => {
    test.setTimeout(120_000)
    const { p1, p1Id } = singlePlayer
    // Cards then enter and leave hands without animation, so a played card
    // leaves the DOM as soon as the server state arrives.
    await p1.emulateMedia({ reducedMotion: 'reduce' })

    await p1.getByTestId('game-option-containmentprotocol').click()
    await p1.getByTestId('create-room-btn').click()
    await expect(p1).toHaveURL(/\/rooms\//)
    const roomId = p1.url().split('/rooms/')[1]

    // Seat 0 (the human) takes the first turn.
    const res = await p1.request.put(`/api/v1/rooms/${roomId}/settings/first_mover_policy`, {
      data: { player_id: p1Id, value: 'fixed' },
    })
    expect(res.ok()).toBe(true)

    for (let i = 1; i <= BOT_COUNT; i++) await addBot(p1, 1 + i)

    await expect(p1.getByTestId('start-game-btn')).toBeEnabled({ timeout: 5000 })
    await p1.getByTestId('start-game-btn').click()
    await expect(p1).toHaveURL(/\/game\//)
    await waitForGameReady(p1)

    const status = p1.getByTestId('cp-status')
    const lastAction = p1.getByTestId('cp-last-action')
    // Rendered once the game state reaches game_over.
    const debrief = p1.getByTestId('cp-debrief')
    const ownCards = p1
      .getByTestId('cp-own-hand')
      .locator('button[data-testid^="cp-own-card-"]:enabled')

    // One hand per teammate (the bots); the own hand is cp-own-hand.
    await expect(p1.locator('[data-testid^="cp-hand-"]')).toHaveCount(BOT_COUNT)
    await expect(status).toContainText('Your turn', { timeout: 10_000 })

    let humanTurns = 0
    let botMovesSeen = 0
    while (humanTurns < MAX_HUMAN_TURNS) {
      // Wait for the turn to come back to the human, or for the game to end
      // on a bot's move.
      await expect(async () => {
        const over = await debrief.isVisible()
        const mine = (await status.textContent())?.includes('Your turn') ?? false
        expect(over || mine).toBe(true)
      }).toPass({ timeout: 15_000 })
      const over = await debrief.isVisible()

      if (humanTurns > 0) {
        // The move just before this point was a bot's, unless the human's own
        // play ended the game.
        const last = (await lastAction.textContent()) ?? ''
        if (!/^You\b/.test(last)) botMovesSeen++
        else expect(over).toBe(true)
      }
      if (over) break

      const card = ownCards.first()
      const cardTestId = await card.getAttribute('data-testid')
      expect(cardTestId).toBeTruthy()
      await card.click()
      await expect(card).toHaveAttribute('aria-pressed', 'true')
      await p1.getByTestId('cp-play').click()
      humanTurns++

      // The server applied the play: the card left the hand (a new one is
      // drawn while the deck lasts) and the turn passed to a bot, unless that
      // play ended the game.
      await expect(p1.getByTestId(cardTestId!)).toHaveCount(0, { timeout: 10_000 })
      await expect(async () => {
        const over = await debrief.isVisible()
        const text = (await status.textContent()) ?? ''
        const botTurn = /'s turn/.test(text) && !/You's turn/.test(text)
        expect(over || botTurn).toBe(true)
      }).toPass({ timeout: 10_000 })
    }

    await expect(debrief, `game did not end within ${MAX_HUMAN_TURNS} human turns`).toBeVisible()
    expect(humanTurns).toBeGreaterThan(0)
    expect(botMovesSeen).toBeGreaterThan(0)

    // End of match summary with the team outcome.
    const summary = p1.getByTestId('match-summary')
    await expect(summary).toBeVisible({ timeout: 10_000 })
    const outcome = p1.getByTestId('cp-summary-outcome')
    await expect(outcome).toHaveAttribute('data-outcome', /^(victory|defeat|completed)$/)
    const titles: Record<string, string> = {
      victory: 'Team victory',
      defeat: 'Team defeat',
      completed: 'Mission complete',
    }
    const result = (await outcome.getAttribute('data-outcome'))!
    await expect(p1.getByTestId('match-summary-title')).toHaveText(titles[result])
    await expect(p1.getByTestId('cp-summary-score')).toContainText('/25')
  })
})
