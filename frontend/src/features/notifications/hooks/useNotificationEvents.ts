import { useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { keys } from '@/lib/queryClient'
import { useSocketStore } from '@/stores/socketStore'

/**
 * Refetches the player's notification list when the gateway pushes a new
 * notification, so the header badge shows it at once instead of on the next
 * 30 s poll. Mounted once in the root layout, for every page.
 */
export function useNotificationEvents(playerId: string | undefined) {
  const gateway = useSocketStore(s => s.gateway)
  const queryClient = useQueryClient()

  useEffect(() => {
    if (!gateway || !playerId) return
    return gateway.on(event => {
      if (event.type === 'notification_received') {
        queryClient.invalidateQueries({ queryKey: keys.notifications(playerId) })
      }
    })
  }, [gateway, playerId, queryClient])
}
