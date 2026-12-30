import { useMutation, useQueryClient } from '@tanstack/react-query'
import { players } from '@/lib/api'
import { keys } from '@/lib/queryClient'
import type { AvatarSpec, PlayerProfile, UpsertProfileRequest } from '@/lib/schema-generated.zod'

/**
 * Saving the avatar or the profile writes the returned profile straight into
 * the profile cache, which every Avatar reads, so the new face shows
 * everywhere at once.
 */
export function useProfileMutations(playerId: string) {
  const qc = useQueryClient()
  const store = (profile: PlayerProfile) => qc.setQueryData(keys.playerProfile(playerId), profile)

  const avatar = useMutation({
    mutationFn: (spec: AvatarSpec) => players.updateAvatar(playerId, spec),
    onSuccess: store,
  })
  const profile = useMutation({
    mutationFn: (body: UpsertProfileRequest) => players.updateProfile(playerId, body),
    onSuccess: store,
  })
  return { avatar, profile }
}
