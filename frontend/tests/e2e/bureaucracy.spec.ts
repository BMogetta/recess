import type { Locator } from '@playwright/test'
import { expect, test } from './fixtures'
import { waitForGameReady } from './helpers'

// One human plays a live two-player Bureaucracy game against a bot until one
// of them is sanctioned, then reads the match summary. The human judges every
// dossier "true" and the aggressive bot bluffs most of the time, so the human
// takes most cards and a tray reaches four of a kind in about 25 rounds. The
// aggressive profile also moves fastest (0.5 to 1 s), so a round takes about
// 2 to 3 s.

// Safety net that keeps the runtime bounded; the game cannot last longer than
// the 54 cards dealt.
const MAX_HUMAN_ACTIONS = 80

test.describe('Bureaucracy', () => {
  test('a human and a bot play a live game to the match summary', async ({ singlePlayer }) => {
    test.setTimeout(240_000)
    const { p1, p1Id } = singlePlayer
    // Cards enter and leave the hand without animation.
    await p1.emulateMedia({ reducedMotion: 'reduce' })

    await p1.getByTestId('game-option-bureaucracy').click()
    await p1.getByTestId('create-room-btn').click()
    await expect(p1).toHaveURL(/\/rooms\//)

    await p1.getByTestId('toolbar-bot').click()
    await expect(p1.getByTestId('add-bot-select')).toBeVisible({ timeout: 5000 })
    await p1.getByTestId('add-bot-select').selectOption('aggressive')
    await p1.getByTestId('add-bot-btn').click()
    await expect(p1.getByTestId('player-count')).toContainText('2/6', { timeout: 5000 })
    await p1.keyboard.press('Escape')

    await expect(p1.getByTestId('start-game-btn')).toBeEnabled({ timeout: 5000 })
    await p1.getByTestId('start-game-btn').click()
    await expect(p1).toHaveURL(/\/game\//)
    await waitForGameReady(p1)

    const ownSeat = p1.getByTestId('bu-own-seat')
    const over = ownSeat.locator('[data-over]')
    const composer = p1.getByTestId('bu-composer')
    const respond = p1.getByTestId('bu-respond')
    const summary = p1.getByTestId('match-summary')
    const handCards = ownSeat.locator('[data-testid^="card-hand-slot-"]')
    await expect(handCards.first()).toBeVisible({ timeout: 10_000 })

    /**
     * Runs one action on an open panel. The turn timer (5 s on the test
     * stack) can play the turn first; the panel then closes under the click,
     * which is not a failure. Any other error is.
     */
    async function act(panel: Locator, steps: () => Promise<void>): Promise<boolean> {
      try {
        await steps()
      } catch (err) {
        if (await panel.isVisible()) throw err
        return false
      }
      await expect(panel).toBeHidden({ timeout: 10_000 })
      return true
    }

    let offers = 0
    let verdicts = 0
    for (let i = 0; i < MAX_HUMAN_ACTIONS; i++) {
      // The human's turn to offer or respond, or the end of the game (it can
      // end on the bot's verdict).
      await expect(composer.or(respond).or(over).or(summary).first()).toBeVisible({
        timeout: 15_000,
      })
      if ((await over.count()) > 0 || (await summary.isVisible())) break

      if (await respond.isVisible()) {
        const done = await act(respond, () =>
          p1.getByTestId('bu-judge-true').click({ timeout: 5000 }),
        )
        if (done) verdicts++
        continue
      }

      const done = await act(composer, async () => {
        // The top card of the fan is the only one nothing covers.
        await handCards.last().locator('button').first().click({ timeout: 5000 })
        // The recipient is picked at their seat (already picked with one).
        await p1
          .locator('[data-testid^="seat-target-"]:not([disabled])')
          .first()
          .click({ timeout: 5000 })
        await p1.getByTestId('bu-declare-tax_audit').click({ timeout: 5000 })
        await p1.getByTestId('bu-send').click({ timeout: 5000 })
      })
      if (done) offers++
    }

    await expect(over, `game did not end within ${MAX_HUMAN_ACTIONS} human actions`).toHaveCount(
      1,
      { timeout: 15_000 },
    )
    // Both kinds of turn were played from the UI.
    expect(offers).toBeGreaterThan(0)
    expect(verdicts).toBeGreaterThan(0)

    // The match summary names the loser and lists both trays.
    await expect(summary).toBeVisible({ timeout: 10_000 })
    await expect(p1.getByTestId('match-summary-reason')).toHaveText(
      /is sanctioned: four .+ in the tray\.|has no dossier left to start a round\./,
    )
    const rows = summary.locator('[data-testid^="bu-summary-"]')
    await expect(rows).toHaveCount(2)
    await expect(summary.locator('[data-loser]')).toHaveCount(1)
    const humanLost =
      (await p1.getByTestId(`bu-summary-${p1Id}`).getAttribute('data-loser')) !== null
    const title = p1.getByTestId('match-summary-title')
    if (humanLost) await expect(title).toHaveText(/ wins$/)
    else await expect(title).toHaveText('You won')
  })
})
