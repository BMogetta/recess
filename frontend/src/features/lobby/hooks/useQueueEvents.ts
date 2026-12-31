import { useNavigate } from '@tanstack/react-router'
import { useEffect } from 'react'
import { playUiSound } from '@/lib/sfx'
import { useQueueStore } from '@/stores/queueStore'
import { useRoomStore } from '@/stores/roomStore'
import { useSocketStore } from '@/stores/socketStore'

/**
 * Applies ranked queue events from the player channel to the queue store.
 * Mounted once at the app root: a player who queues and then leaves the
 * lobby must still see match_found, or the proposal times out and costs
 * them a decline strike.
 */
export function useQueueEvents() {
  const gateway = useSocketStore(s => s.gateway)
  const setQueued = useQueueStore(s => s.setQueued)
  const setMatchFound = useQueueStore(s => s.setMatchFound)
  const clearQueue = useQueueStore(s => s.clearQueue)
  const handleMatchReady = useRoomStore(s => s.handleMatchReady)
  const navigate = useNavigate()

  useEffect(() => {
    if (!gateway) return

    const off = gateway.on(event => {
      if (event.type === 'match_found') {
        playUiSound('match_found')
        setMatchFound(event.payload.match_id)
      }

      if (event.type === 'match_cancelled') {
        clearQueue()
      }

      if (event.type === 'match_ready') {
        const payload = event.payload
        // The proposal is over once the game starts. Leaving it in the store
        // shows a stale "Match found" panel when the player is back in the
        // lobby, with no way to queue again.
        clearQueue()
        handleMatchReady(payload.room_id)
        navigate({
          to: '/game/$sessionId',
          params: { sessionId: payload.session_id },
        })
      }

      if (event.type === 'queue_left') {
        clearQueue()
      }

      if (event.type === 'queue_joined') {
        // The server put us back in the queue after a proposal fell through
        // (opponent declined, timed out or was banned, or the match could
        // not be started): close the match prompt and show the search.
        setQueued(Date.now())
      }
    })

    return () => off()
  }, [gateway, setMatchFound, clearQueue, navigate, setQueued, handleMatchReady])
}
