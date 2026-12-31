import { useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { NotificationType } from '@/lib/api'
import { keys } from '@/lib/queryClient'
import { useSocketStore } from '@/stores/socketStore'

/** Notifications that change the player's friends or pending requests. */
const FRIENDSHIP_NOTIFICATIONS: ReadonlySet<string> = new Set([
  NotificationType.FriendRequest,
  NotificationType.FriendRequestAccepted,
])

/**
 * Refetches the player's notification list when the gateway pushes a new
 * notification, so the header badge shows it at once instead of on the next
 * 30 s poll. A friend request or an accepted one also refetches the friends
 * lists: the pending list loads with the page and stays fresh for 30 s, so a
 * request that arrives after that would not show in the panel until then.
 * Mounted once in the root layout, for every page.
 */
export function useNotificationEvents(playerId: string | undefined) {
  const gateway = useSocketStore(s => s.gateway)
  const queryClient = useQueryClient()

  useEffect(() => {
    if (!gateway || !playerId) return
    return gateway.on(event => {
      if (event.type !== 'notification_received') return
      queryClient.invalidateQueries({ queryKey: keys.notifications(playerId) })
      if (FRIENDSHIP_NOTIFICATIONS.has(event.payload.type)) {
        // Prefix key: covers the friends list, pending requests and friend games.
        queryClient.invalidateQueries({ queryKey: keys.friends(playerId) })
      }
    })
  }, [gateway, playerId, queryClient])
}
