import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { type BlockedPlayer, blocks } from '@/features/friends/api'
import { keys } from '@/lib/queryClient'
import { useAppStore } from '@/stores/store'
import { type AvatarSpec, defaultAvatarSpec } from '@/ui/avatar'
import { useToast } from '@/ui/Toast'
import { catchToAppError } from '@/utils/errors'

/**
 * Block and unblock players, plus the caller's block list from the server
 * (Settings > Blocked Players, the profile's Block/Unblock button). A block
 * or unblock updates the cached list at once and then refetches it.
 */
export function useBlockPlayer() {
  const { t } = useTranslation()
  const player = useAppStore(s => s.player)!
  const toast = useToast()
  const qc = useQueryClient()

  const blockedQuery = useQuery<BlockedPlayer[]>({
    queryKey: keys.blockedPlayers(player.id),
    queryFn: () => blocks.list(player.id),
    staleTime: 60_000,
  })
  const blockedPlayers = blockedQuery.data ?? []

  const blockMut = useMutation({
    mutationFn: ({ targetId }: { targetId: string; username: string; avatar?: AvatarSpec }) =>
      blocks.block(player.id, targetId),
    onSuccess: async (_data, { targetId, username, avatar }) => {
      // Show the block right away; the refetch brings the stored row. A list
      // fetch already in flight is cancelled so it cannot overwrite this.
      await qc.cancelQueries({ queryKey: keys.blockedPlayers(player.id) })
      const current = qc.getQueryData<BlockedPlayer[]>(keys.blockedPlayers(player.id)) ?? []
      if (!current.some(b => b.player_id === targetId)) {
        qc.setQueryData<BlockedPlayer[]>(keys.blockedPlayers(player.id), [
          {
            player_id: targetId,
            username,
            avatar: avatar ?? defaultAvatarSpec(targetId),
            blocked_at: new Date().toISOString(),
          },
          ...current,
        ])
      }
      qc.invalidateQueries({ queryKey: keys.blockedPlayers(player.id) })
      // Remove from friends list since blocking removes friendship server-side
      qc.invalidateQueries({ queryKey: keys.friends(player.id) })
      qc.invalidateQueries({ queryKey: keys.friendsPending(player.id) })
      toast.showInfo(t('friends.blocked', { username }))
    },
    onError: e => toast.showError(catchToAppError(e)),
  })

  const unblockMut = useMutation({
    mutationFn: (targetId: string) => blocks.unblock(player.id, targetId),
    onSuccess: async (_data, targetId) => {
      await qc.cancelQueries({ queryKey: keys.blockedPlayers(player.id) })
      const current = qc.getQueryData<BlockedPlayer[]>(keys.blockedPlayers(player.id)) ?? []
      qc.setQueryData<BlockedPlayer[]>(
        keys.blockedPlayers(player.id),
        current.filter(b => b.player_id !== targetId),
      )
      qc.invalidateQueries({ queryKey: keys.blockedPlayers(player.id) })
      const removed = current.find(b => b.player_id === targetId)
      toast.showInfo(t('friends.unblocked', { username: removed?.username ?? t('common.player') }))
    },
    onError: e => toast.showError(catchToAppError(e)),
  })

  const isBlocked = (targetId: string) => blockedPlayers.some(b => b.player_id === targetId)

  return {
    blockedPlayers,
    /** The list has loaded at least once, so `isBlocked` is trustworthy. */
    blockedLoaded: blockedQuery.isSuccess,
    blockedError: blockedQuery.isError,
    retryBlocked: blockedQuery.refetch,
    block: blockMut.mutate,
    unblock: unblockMut.mutate,
    isBlocked,
    blockPending: blockMut.isPending,
    unblockPending: unblockMut.isPending,
  }
}
