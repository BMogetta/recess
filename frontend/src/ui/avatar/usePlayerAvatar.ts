import { QueryClient, QueryClientContext, useQuery } from '@tanstack/react-query'
import { useContext, useMemo } from 'react'
import { players } from '@/lib/api'
import { keys } from '@/lib/queryClient'
import { type AvatarSpec, defaultAvatarSpec } from './avatarSpec'

// Used only when no QueryClientProvider is mounted (isolated component
// tests); the query is disabled then, so this client never fetches.
const inertClient = new QueryClient()

/** How long a fetched avatar stays fresh. Saving one invalidates it. */
const AVATAR_STALE_MS = 5 * 60_000

/**
 * The avatar spec of a player: the one in their public profile, or the
 * deterministic default (the same one the server generates) while the
 * profile loads, when it fails, or outside a QueryClientProvider. Shares the
 * profile query cache, so a player shown in many places is fetched once.
 */
export function usePlayerAvatar(playerId: string, enabled = true): AvatarSpec {
  const client = useContext(QueryClientContext)
  const fallback = useMemo(() => defaultAvatarSpec(playerId), [playerId])
  const { data } = useQuery(
    {
      queryKey: keys.playerProfile(playerId),
      queryFn: () => players.profile(playerId),
      enabled: enabled && !!client && playerId !== '',
      staleTime: AVATAR_STALE_MS,
      // One request per player on screen: keep avatar observers from adding
      // retries and focus refetches on top (user-service is rate limited per
      // client). A failure just keeps the default face.
      retry: false,
      refetchOnWindowFocus: false,
      select: profile => profile.avatar,
    },
    client ?? inertClient,
  )
  return data ?? fallback
}
