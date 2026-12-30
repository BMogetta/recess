import { useQuery } from '@tanstack/react-query'
import { friends } from '@/features/friends/api'
import { keys } from '@/lib/queryClient'

/**
 * Pending friend requests for the friends entry badge. Both entries (floating
 * button, header item) call it, each enabled only while it renders.
 */
export function usePendingFriendCount(playerId: string, enabled: boolean): number {
  const { data } = useQuery({
    queryKey: keys.friendsPending(playerId),
    queryFn: () => friends.pending(playerId),
    enabled,
    refetchInterval: 30_000,
  })
  return data?.length ?? 0
}
