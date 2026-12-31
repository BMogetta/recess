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
import { setupRoom } from './helpers'

test.beforeEach(skipOutsideFirstShard)

const FLAG = 'chat-enabled'

/** Opens the chat sheet on the stacked layout; wide screens dock it. */
async function showChat(page: Page) {
  const toggle = page.getByTestId('toolbar-chat')
  if (await toggle.isVisible()) await toggle.click()
}

/**
 * Sends an empty message, which stores nothing: the chat gate runs before
 * body validation, so it answers 503 while chat is off and 400 while on.
 */
async function sendsPaused(page: Page, roomId: string): Promise<boolean> {
  const res = await page.request.post(`/api/v1/rooms/${roomId}/messages`, {
    data: { content: '' },
  })
  return res.status() === 503
}

/** Opens the DM conversation with `otherId` from the header inbox. */
async function openDm(page: Page, otherId: string) {
  await page.getByTestId('dm-envelope-btn').click()
  await page.getByTestId(`dm-conversation-${otherId}`).click({ timeout: 10_000 })
}

test.describe('Feature flag chat-enabled', () => {
  test('pauses room chat, DM sends and both chat inputs while off', async ({ players }) => {
    const { p1, p2, p1Id, p2Id } = players
    await resetFlag(FLAG)
    const { roomId } = await setupRoom(p1, p2)
    await expectEventually(() => sendsPaused(p1, roomId), false)
    await showChat(p1)
    await expect(p1.getByTestId('chat-input')).toBeVisible({ timeout: FLAG_PROPAGATION_MS })

    // A DM while chat is on gives P2 a conversation with P1 in the inbox.
    const dm = await p1.request.post(`/api/v1/players/${p2Id}/dm`, {
      data: { content: `before the pause ${Date.now()}` },
    })
    expect(dm.ok()).toBe(true)
    await openDm(p2, p1Id)
    await expect(p2.getByTestId('dm-input')).toBeVisible({ timeout: FLAG_PROPAGATION_MS })

    await withFlag(FLAG, false, async () => {
      await expectEventually(() => sendsPaused(p1, roomId), true)
      const res = await p1.request.post(`/api/v1/rooms/${roomId}/messages`, {
        data: { content: 'while paused' },
      })
      expect(res.status()).toBe(503)
      expect(await res.json()).toMatchObject({ error: 'chat_disabled' })

      // Reading history still works with chat off.
      const history = await p1.request.get(`/api/v1/rooms/${roomId}/messages`)
      expect(history.ok()).toBe(true)

      await expectAfterReload(p1, async () => {
        await showChat(p1)
        await expect(p1.getByTestId('chat-paused')).toBeVisible({ timeout: 10_000 })
        await expect(p1.getByTestId('chat-input')).toHaveCount(0)
      })

      // DM sends pass the same gate.
      const dmRes = await p1.request.post(`/api/v1/players/${p2Id}/dm`, {
        data: { content: 'while paused' },
      })
      expect(dmRes.status()).toBe(503)
      expect(await dmRes.json()).toMatchObject({ error: 'chat_disabled' })

      await expectAfterReload(p2, async () => {
        await openDm(p2, p1Id)
        await expect(p2.getByTestId('dm-paused')).toBeVisible({ timeout: 10_000 })
        await expect(p2.getByTestId('dm-input')).toHaveCount(0)
      })
    })

    // On again: sends pass and the open pages bring the inputs back on their
    // next flag poll.
    await expectEventually(() => sendsPaused(p1, roomId), false)
    await expect(p1.getByTestId('chat-input')).toBeVisible({ timeout: FLAG_PROPAGATION_MS })
    await expect(p1.getByTestId('chat-paused')).toHaveCount(0)
    // The DM conversation P2 left open brings its input back the same way.
    await expect(p2.getByTestId('dm-input')).toBeVisible({ timeout: FLAG_PROPAGATION_MS })
    await expect(p2.getByTestId('dm-paused')).toHaveCount(0)
  })
})
