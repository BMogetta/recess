import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useRoomStore } from '@/stores/roomStore'
import { SessionLoadError } from './components/SessionLoadError'
import { GameLoading } from './GameLoading'
import { gameSessionQuery } from './session-load-error'

interface Props {
  sessionId: string
  onReady: () => void
  onTimeout: () => void
}

/**
 * Loads the session before the loading screen, which needs its game id.
 * A failed read shows SessionLoadError instead of an empty page.
 *
 * @testability
 * Mock `sessions.get` from `@/lib/api/sessions` and `useNavigate`.
 */
export function GameLoadingGate({ sessionId, onReady, onTimeout }: Props) {
  const navigate = useNavigate()
  const leaveRoom = useRoomStore(s => s.leaveRoom)
  const { data, error, refetch, isFetching } = useQuery(gameSessionQuery(sessionId))

  if (error && !data?.session) {
    return (
      <SessionLoadError
        error={error}
        retrying={isFetching}
        onRetry={() => refetch()}
        onBackToLobby={() => {
          leaveRoom()
          navigate({ to: '/', replace: true })
        }}
      />
    )
  }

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
