import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useState } from 'react'
import { requireAuth } from '@/lib/authGuards'
import { useGameMusic } from '@/lib/sfx'
import { Game } from '../features/game/Game'
import { GameLoadingGate } from '../features/game/GameLoadingGate'
import { gameSessionQuery } from '../features/game/session-load-error'
import { useRoomStore } from '../stores/roomStore'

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
  const { data } = useQuery(gameSessionQuery(sessionId))
  useGameMusic(data?.session?.game_id)

  const handleReady = () => setGameReady(true)
  const handleTimeout = () => {
    window.location.href = '/'
  }

  if (!isSpectator && !gameReady) {
    return <GameLoadingGate sessionId={sessionId} onReady={handleReady} onTimeout={handleTimeout} />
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
