import { useNavigate } from '@tanstack/react-router'
import { useEffect } from 'react'
import { playUiSound } from '@/lib/sfx'
import { useQueueStore } from '@/stores/queueStore'
import { useRoomStore } from '@/stores/roomStore'
import { useSocketStore } from '@/stores/socketStore'
import { queue } from '../api'

/**
 * Applies ranked queue events from the player channel to the queue store.
 * Mounted once at the app root: a player who queues and then leaves the
 * lobby must still see match_found, or the proposal times out and costs
 * them a decline strike.
 *
 * Events published while the socket was down are lost, so on mount and on
 * every ws_connected (first connect and each reconnect) it also reads the
 * queue status and applies it: a proposal made meanwhile shows its prompt
 * again.
 */
export function useQueueEvents() {
  const gateway = useSocketStore(s => s.gateway)
  const setQueued = useQueueStore(s => s.setQueued)
  const setMatchFound = useQueueStore(s => s.setMatchFound)
  const clearQueue = useQueueStore(s => s.clearQueue)
  const syncStatus = useQueueStore(s => s.syncStatus)
  const handleMatchReady = useRoomStore(s => s.handleMatchReady)
  const navigate = useNavigate()

  useEffect(() => {
    if (!gateway) return
    let active = true

    const syncFromServer = () => {
      const epoch = useQueueStore.getState().queueEpoch
      queue
        .status()
        .then(status => {
          if (!active) return
          const before = useQueueStore.getState()
          syncStatus(epoch, status)
          const after = useQueueStore.getState()
          if (after.queueStatus === 'match_found' && after.queueEpoch !== before.queueEpoch) {
            playUiSound('match_found')
          }
        })
        // Best effort: the queue events still arrive, and the next reconnect
        // reads the status again.
        .catch(() => {})
    }

    const off = gateway.on(event => {
      if (event.type === 'ws_connected') syncFromServer()

      if (event.type === 'match_found') {
        // A status read may have shown this proposal (and played the sound)
        // before its event arrived.
        const shown = useQueueStore.getState()
        if (shown.queueStatus !== 'match_found' || shown.matchId !== event.payload.match_id) {
          playUiSound('match_found')
          setMatchFound(event.payload.match_id)
        }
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

    // The socket may have opened before this listener attached, so read once
    // now as well.
    syncFromServer()

    return () => {
      active = false
      off()
    }
  }, [gateway, setMatchFound, clearQueue, navigate, setQueued, handleMatchReady, syncStatus])
}
