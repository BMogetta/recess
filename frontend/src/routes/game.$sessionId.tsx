import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useState } from 'react'
import { sessions } from '@/lib/api/sessions'
import { requireAuth } from '@/lib/authGuards'
import { keys } from '@/lib/queryClient'
import { useGameMusic } from '@/lib/sfx'
import { Game } from '../features/game/Game'
import { GameLoading } from '../features/game/GameLoading'
import { useRoomStore } from '../stores/roomStore'

function GameLoadingWrapper({
  sessionId,
  onReady,
  onTimeout,
}: {
  sessionId: string
  onReady: () => void
  onTimeout: () => void
}) {
  const { data } = useQuery({
    queryKey: keys.session(sessionId),
    queryFn: () => sessions.get(sessionId),
    staleTime: Infinity,
  })

  if (!data?.session) {
    return null
  }

  return (
    <GameLoading
      sessionId={sessionId}
      gameId={data.session.game_id}
      solo={data.session.solo === true}
      onReady={onReady}
      onTimeout={onTimeout}
    />
  )
}

/**
 * Gate component that manages the loading → game transition.
 * Keyed by sessionId in the parent so React remounts it entirely
 * on rematch — no stale gameReady state leaking between sessions.
 */
function GameGate({ sessionId }: { sessionId: string }) {
  const isSpectator = useRoomStore(s => s.isSpectator)
  const [gameReady, setGameReady] = useState(false)
  // The game's music plays from the loading screen on, for players and
  // spectators alike (the same cached query the loading screen reads).
  const { data } = useQuery({
    queryKey: keys.session(sessionId),
    queryFn: () => sessions.get(sessionId),
    staleTime: Infinity,
  })
  useGameMusic(data?.session?.game_id)

  const handleReady = () => setGameReady(true)
  const handleTimeout = () => {
    window.location.href = '/'
  }

  if (!isSpectator && !gameReady) {
    return (
      <GameLoadingWrapper sessionId={sessionId} onReady={handleReady} onTimeout={handleTimeout} />
    )
  }

  return <Game sessionId={sessionId} />
}

export const Route = createFileRoute('/game/$sessionId')({
  beforeLoad: requireAuth,
  component: () => {
    const { sessionId } = Route.useParams()
    return <GameGate key={sessionId} sessionId={sessionId} />
  },
})
