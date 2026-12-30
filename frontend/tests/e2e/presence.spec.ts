import { expect, test } from './fixtures'
import { setupAndStartGame, setupRoom } from './helpers'

// Known product bug: when a player socket closes while subscribed to a room,
// ws-gateway drops the subscription but publishes neither presence_update
// (online=false) nor spectator_left to the room, so other members never see
// the change. Expected to fail until that is fixed; Playwright reports an
// unexpected pass, which is the signal to remove this marker.
const SOCKET_CLOSE_BUG =
  'ws-gateway does not publish presence/spectator updates when a player socket closes'

test.describe('Player presence', () => {
  test('presence dot shown in room player list', async ({ players }) => {
    const { p1, p2, p2Id } = players

    await setupRoom(p1, p2)

    await expect(p1.locator(`[data-testid="presence-dot-${p2Id}"]`)).toHaveAttribute(
      'data-online',
      'true',
      { timeout: 10_000 },
    )
  })

  test('presence dot goes offline when player leaves room', async ({ players }) => {
    test.fail(true, SOCKET_CLOSE_BUG)
    // Let the 30s assertion fail on its own: a test timeout is not an expected failure.
    test.setTimeout(60_000)
    const { p1, p2, p2Id } = players

    await setupRoom(p1, p2)

    await expect(p1.locator(`[data-testid="presence-dot-${p2Id}"]`)).toHaveAttribute(
      'data-online',
      'true',
      { timeout: 10_000 },
    )

    // P2 navigates away — WS closes, presence deleted.
    await p2.goto('/')

    await expect(p1.locator(`[data-testid="presence-dot-${p2Id}"]`)).toHaveAttribute(
      'data-online',
      'false',
      { timeout: 30_000 },
    )
  })

  test('opponent presence indicator shown during game', async ({ players }) => {
    const { p1, p2, p1Id } = players

    await setupAndStartGame(p1, p2, p1Id)

    await expect(p1.getByTestId('opponent-presence-dot')).toHaveAttribute('data-online', 'true', {
      timeout: 10_000,
    })
    await expect(p2.getByTestId('opponent-presence-dot')).toHaveAttribute('data-online', 'true', {
      timeout: 10_000,
    })
  })

  test('opponent presence goes offline when opponent disconnects during game', async ({
    players,
  }) => {
    const { p1, p2, p1Id, p2Ctx } = players
    test.fail(true, SOCKET_CLOSE_BUG)
    // Let the 30s assertion fail on its own: a test timeout is not an expected failure.
    test.setTimeout(60_000)

    await setupAndStartGame(p1, p2, p1Id)

    await expect(p1.getByTestId('opponent-presence-dot')).toHaveAttribute('data-online', 'true', {
      timeout: 10_000,
    })

    // P2 closes their context — simulates disconnect.
    await p2Ctx.close()

    await expect(p1.getByTestId('opponent-presence-dot')).toHaveAttribute('data-online', 'false', {
      timeout: 30_000,
    })
  })

  test('opponent presence dot flips online/offline during disconnect', async ({ players }) => {
    test.fail(true, SOCKET_CLOSE_BUG)
    // Let the 30s assertion fail on its own: a test timeout is not an expected failure.
    test.setTimeout(60_000)
    const { p1, p2, p1Id, p2Ctx } = players

    await setupAndStartGame(p1, p2, p1Id)

    await expect(p1.getByTestId('opponent-presence-dot')).toHaveAttribute('data-online', 'true', {
      timeout: 10_000,
    })

    // P2 disconnects.
    await p2Ctx.close()

    await expect(p1.getByTestId('opponent-presence-dot')).toHaveAttribute('data-online', 'false', {
      timeout: 30_000,
    })
  })
})
