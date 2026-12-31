import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

/** Remove friendship between two players (idempotent). */
async function cleanFriendship(page: Page, playerId: string, otherId: string) {
  await page.request.delete(`/api/v1/players/${playerId}/friends/${otherId}`).catch(() => {})
  await page.request
    .delete(`/api/v1/players/${playerId}/friends/${otherId}/decline`)
    .catch(() => {})
}

interface Notification {
  id: string
  type: string
  action_taken: string | null
  payload: { from_player_id?: string } | null
}

/**
 * True for a pending friend request from `fromId`. Pool players are reused by
 * other tests, so the addressee may hold pending requests from other senders.
 */
function isPendingRequestFrom(n: Notification, fromId: string): boolean {
  return (
    n.type === 'friend_request' && n.action_taken == null && n.payload?.from_player_id === fromId
  )
}

test.describe('Notifications', () => {
  test('friend request creates notification for addressee', async ({ players }) => {
    const { p1, p2, p1Id, p2Id } = players

    await cleanFriendship(p1, p1Id, p2Id)
    await cleanFriendship(p2, p2Id, p1Id)

    // P1 sends friend request to P2 via API.
    const res = await p1.request.post(`/api/v1/players/${p1Id}/friends/${p2Id}`)
    expect(res.ok()).toBe(true)

    // Verify notification was created via API (include_read=true to see all).
    await expect
      .poll(
        async () => {
          const r = await p2.request.get(
            `/api/v1/players/${p2Id}/notifications?include_read=true&limit=50&offset=0`,
          )
          if (!r.ok()) return false
          const data = await r.json()
          return data.items.some((n: Notification) => isPendingRequestFrom(n, p1Id))
        },
        { timeout: 10_000, message: 'P2 should have a friend_request notification' },
      )
      .toBe(true)
  })

  test('accepting notification via API creates friendship', async ({ players }) => {
    const { p1, p2, p1Id, p2Id } = players

    await cleanFriendship(p1, p1Id, p2Id)
    await cleanFriendship(p2, p2Id, p1Id)

    // Send request via API.
    await p1.request.post(`/api/v1/players/${p1Id}/friends/${p2Id}`)

    // Poll for the notification (service may need a moment after rebuild).
    let friendReqNotif: { id: string } | undefined
    await expect
      .poll(
        async () => {
          const r = await p2.request.get(
            `/api/v1/players/${p2Id}/notifications?include_read=true&limit=50&offset=0`,
          )
          if (!r.ok()) return false
          const d = await r.json()
          friendReqNotif = d.items.find((n: Notification) => isPendingRequestFrom(n, p1Id))
          return !!friendReqNotif
        },
        { timeout: 10_000, message: 'P2 should have a friend_request notification' },
      )
      .toBe(true)

    const acceptRes = await p2.request.post(`/api/v1/notifications/${friendReqNotif.id}/accept`)
    expect(acceptRes.ok()).toBe(true)

    // Both should now be friends.
    await expect
      .poll(
        async () => {
          const r = await p1.request.get(`/api/v1/players/${p1Id}/friends`)
          if (!r.ok()) return false
          const friends = await r.json()
          if (!Array.isArray(friends)) return false
          return friends.some((f: { friend_id: string }) => f.friend_id === p2Id)
        },
        { timeout: 10_000, message: 'P1 should see P2 as friend after accept' },
      )
      .toBe(true)
  })

  test('notification badge shows unread count', async ({ players }) => {
    const { p1, p2, p1Id, p2Id } = players

    await cleanFriendship(p1, p1Id, p2Id)
    await cleanFriendship(p2, p2Id, p1Id)

    // P2's unread notifications (the default without include_read).
    const unreadList = async (): Promise<Notification[] | null> => {
      const r = await p2.request.get(`/api/v1/players/${p2Id}/notifications?limit=50&offset=0`)
      return r.ok() ? (await r.json()).items : null
    }
    // Pool players keep unread notifications from earlier tests and retries,
    // including pending requests from P1 whose friendship was since removed,
    // so only a notification that was not there before the POST counts.
    const before = new Set((await unreadList())?.map(n => n.id) ?? [])

    // Send request to create a notification.
    const res = await p1.request.post(`/api/v1/players/${p1Id}/friends/${p2Id}`)
    expect(res.ok()).toBe(true)

    // notification-service stores the notification asynchronously, after the
    // POST returns. Wait until it is in the unread list, so the page load
    // below fetches it instead of racing it, and keep the unread count: the
    // badge must show exactly that, not just any digit.
    let unread = 0
    await expect
      .poll(
        async () => {
          const items = await unreadList()
          if (!items) return false
          unread = items.length
          return items.some(n => !before.has(n.id) && isPendingRequestFrom(n, p1Id))
        },
        { timeout: 10_000, message: 'P2 should have a new unread friend_request notification' },
      )
      .toBe(true)

    // The badge caps at "9+" (the header lists at most 20, all unread).
    const expected = unread > 9 ? '9+' : String(unread)
    await p2.reload()
    const bell = p2.getByTestId('notifications-btn')
    await expect(bell).toBeVisible({ timeout: 10_000 })
    // The button's text is its label followed by the badge.
    await expect
      .poll(async () => (await bell.textContent())?.match(/(9\+|\d+)\s*$/)?.[1] ?? null, {
        timeout: 10_000,
        message: `Notification badge should show ${expected}`,
      })
      .toBe(expected)
  })
})
