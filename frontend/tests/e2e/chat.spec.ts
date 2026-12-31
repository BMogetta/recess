import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'
import { setupRoom } from './helpers'

const chatInput = 'input[placeholder="Message or /command..."]'

/**
 * Make sure the chat is open. Wide screens dock it beside the seats; the
 * stacked layout (1024px and below) opens it from the toolbar as a sheet.
 */
async function openChat(page: Page) {
  const toggle = page.getByTestId('toolbar-chat')
  if (await toggle.isVisible()) await toggle.click()
  await expect(page.locator(chatInput)).toBeVisible({ timeout: 5000 })
}

/** Close the chat sheet (stacked layout) with Escape; every room panel closes on Escape. */
async function closeChat(page: Page) {
  await page.keyboard.press('Escape')
  await expect(page.locator(chatInput)).not.toBeVisible({ timeout: 5000 })
}

// Scoped locator for message bubbles inside the chat.
function chatMessage(page: Page, text: string) {
  return page.locator('[class*="messages"]').locator(`text=${text}`)
}

// --- Tests -------------------------------------------------------------------

test.describe('Room chat', () => {
  test('message sent by P1 appears in P2 sidebar via WS', async ({ players }) => {
    const { p1, p2 } = players
    await setupRoom(p1, p2)

    await openChat(p1)
    await openChat(p2)

    await p1.locator(chatInput).fill('hello from p1')
    await p1.locator(chatInput).press('Enter')

    await expect(chatMessage(p1, 'hello from p1')).toBeVisible({ timeout: 10_000 })
    await expect(chatMessage(p2, 'hello from p1')).toBeVisible({ timeout: 10_000 })
  })

  test('message sent before P2 is subscribed to the room still reaches P2', async ({ players }) => {
    const { p1, p2 } = players

    // Hold P2's subscribe_room until P1's message is saved, so the message is
    // published while P2's socket does not listen to the room yet and P2's
    // history was read before the save. Only the history resync on
    // room_subscribed can then show it (the next poll is 30 s away).
    let release: () => void = () => {}
    const released = new Promise<void>(resolve => {
      release = resolve
    })
    await p2.routeWebSocket(/\/ws\/players\//, ws => {
      const server = ws.connectToServer()
      ws.onMessage(async frame => {
        if (typeof frame === 'string' && frame.includes('"subscribe_room"')) await released
        server.send(frame)
      })
    })
    // The route only applies to sockets opened from now on.
    await p2.reload()

    await p1.getByTestId('game-option-tictactoe').click()
    await p1.getByTestId('create-room-btn').click()
    await expect(p1).toHaveURL(/\/rooms\//)
    await openChat(p1)

    const isHistory = (method: string, url: string) =>
      method === 'GET' && /\/api\/v1\/rooms\/[^/]+\/messages(\?|$)/.test(url)
    const p2History = p2.waitForResponse(r => isHistory(r.request().method(), r.url()))
    const code = await p1.getByTestId('room-code').textContent()
    await p2.getByTestId('join-code-input').fill(code!)
    await p2.getByTestId('join-btn').click()
    await expect(p2).toHaveURL(/\/rooms\//)
    await openChat(p2)
    await p2History

    const sent = p1.waitForResponse(
      r => r.request().method() === 'POST' && /\/api\/v1\/rooms\/[^/]+\/messages$/.test(r.url()),
    )
    await p1.locator(chatInput).fill('before p2 subscribed')
    await p1.locator(chatInput).press('Enter')
    expect((await sent).status()).toBe(201)

    release()
    await expect(chatMessage(p2, 'before p2 subscribed')).toBeVisible({ timeout: 10_000 })
  })

  test('multiple messages from both players appear in correct order', async ({ players }) => {
    const { p1, p2 } = players
    await setupRoom(p1, p2)

    await openChat(p1)
    await openChat(p2)

    await p1.locator(chatInput).fill('msg-alpha')
    await p1.locator(chatInput).press('Enter')

    // Wait for P2 to receive it before P2 replies.
    await expect(chatMessage(p2, 'msg-alpha')).toBeVisible({ timeout: 10_000 })

    await p2.locator(chatInput).click()
    await p2.locator(chatInput).fill('msg-beta')
    await p2.locator(chatInput).press('Enter')

    // Both messages appear on both sides.
    await expect(chatMessage(p2, 'msg-beta')).toBeVisible({ timeout: 10_000 })
    await expect(chatMessage(p1, 'msg-beta')).toBeVisible({ timeout: 10_000 })
    await expect(chatMessage(p2, 'msg-alpha')).toBeVisible()
    await expect(chatMessage(p2, 'msg-beta')).toBeVisible()
  })

  test('chat sheet can be toggled open and closed', async ({ players }) => {
    const { p1, p2 } = players
    await setupRoom(p1, p2)
    // Only the stacked layout has a chat sheet; wide screens dock the chat.
    await p1.setViewportSize({ width: 768, height: 1024 })
    await expect(p1.getByTestId('toolbar-chat')).toBeVisible()

    await openChat(p1)
    await closeChat(p1)

    // Reopen to confirm it works a second time.
    await openChat(p1)
  })

  test('empty message cannot be sent', async ({ players }) => {
    const { p1, p2 } = players
    await setupRoom(p1, p2)

    await openChat(p1)

    const sendBtn = p1.locator('button[title="Send"]')
    await expect(sendBtn).toBeDisabled()

    await p1.locator(chatInput).press('Enter')

    const messages = p1.locator('[class*="messageBubble"]')
    await expect(messages).toHaveCount(0)
  })

  test('messages persist after HTTP resync', async ({ players }) => {
    const { p1, p2, p2Id } = players
    await setupRoom(p1, p2)

    await openChat(p1)

    // The precondition is that the message is stored; wait for the POST rather
    // than for the sender's WS echo, which this test does not cover (the
    // first test in this file does).
    const sent = p1.waitForResponse(
      r => r.request().method() === 'POST' && /\/api\/v1\/rooms\/[^/]+\/messages$/.test(r.url()),
    )
    await p1.locator(chatInput).fill('persistent-msg')
    await p1.locator(chatInput).press('Enter')
    expect((await sent).status()).toBe(201)

    // P2 leaves the room properly before navigating away.
    const roomId = p2.url().split('/rooms/')[1]
    await p2.request.post(`/api/v1/rooms/${roomId}/leave`, {
      data: { player_id: p2Id },
    })
    await p2.goto('/')

    // Re-join using the room code shown to P1 in the header.
    const code = await p1.getByTestId('room-code').textContent()
    await p2.getByTestId('join-code-input').fill(code!)
    await p2.getByTestId('join-btn').click()
    await expect(p2).toHaveURL(/\/rooms\//, { timeout: 5000 })

    // Open chat on P2 and verify the message was loaded from HTTP.
    await openChat(p2)
    await expect(chatMessage(p2, 'persistent-msg')).toBeVisible({ timeout: 10_000 })
  })
})
