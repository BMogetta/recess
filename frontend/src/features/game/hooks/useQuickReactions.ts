import { useMutation, useQuery } from '@tanstack/react-query'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { blocks } from '@/features/friends/api'
import { mutes } from '@/features/room/api'
import { sessions } from '@/lib/api/sessions'
import { keys } from '@/lib/queryClient'
import type { QuickReaction, QuickReactionKind } from '@/lib/schema-generated.zod'
import type { GatewaySocket } from '@/lib/ws'
import { REACTION_SHOW_MS, type ShownReaction } from '@/ui/reactions'
import { useToast } from '@/ui/Toast'
import { catchToAppError } from '@/utils/errors'

/**
 * Pause after a send before the picker takes another one. A little above the
 * server's refill (20 per minute, one every 3 s), so the picker never runs
 * into a 429.
 */
export const REACTION_COOLDOWN_MS = 3500

/** How many reaction ids to remember for dropping the echo of our own sends. */
const SEEN_LIMIT = 64

interface Options {
  sessionId: string
  gateway: GatewaySocket | null
  localPlayerId: string
  players: { id: string; username: string }[]
}

export interface QuickReactionsState {
  /** Reactions on screen, by sender id. */
  shown: ReadonlyMap<string, ShownReaction>
  /** The latest reaction as a sentence for the live region; `id` re-announces repeats. */
  announcement: { id: string; text: string } | null
  send: (kind: QuickReactionKind) => void
  /** A send is in flight or cooling down. */
  sendDisabled: boolean
}

/**
 * Reactions from others stay hidden while a mute or block list is missing,
 * so a failed list keeps being retried instead of hiding them until the
 * next window focus.
 */
function listRetry(query: { state: { status: string } }): number | false {
  return query.state.status === 'error' ? 15_000 : false
}

/**
 * Whether a received reaction goes on screen. `hiddenIds` is the viewer's
 * muted and blocked players, or null while those lists are not loaded:
 * other players' reactions wait for them, so a muted player never shows up
 * in that window. The viewer's own reactions always show.
 */
export function shouldShowReaction(
  reaction: Pick<QuickReaction, 'session_id' | 'player_id'>,
  sessionId: string,
  localPlayerId: string,
  hiddenIds: ReadonlySet<string> | null,
): boolean {
  if (reaction.session_id !== sessionId) return false
  if (reaction.player_id === localPlayerId) return true
  if (!hiddenIds) return false
  return !hiddenIds.has(reaction.player_id)
}

/**
 * Quick reactions for the game page: receives `quick_reaction` events, keeps
 * each sender's latest one on screen for REACTION_SHOW_MS, and sends the
 * local player's picks. Reactions from players the viewer muted or blocked
 * (user-service lists, the same ones chat uses) are dropped here.
 */
export function useQuickReactions({
  sessionId,
  gateway,
  localPlayerId,
  players,
}: Options): QuickReactionsState {
  const { t } = useTranslation()
  const toast = useToast()
  const [shown, setShown] = useState<ReadonlyMap<string, ShownReaction>>(() => new Map())
  const [announcement, setAnnouncement] = useState<QuickReactionsState['announcement']>(null)
  const [coolingDown, setCoolingDown] = useState(false)
  const timers = useRef(new Map<string, number>())
  const seen = useRef<string[]>([])

  const mutesQuery = useQuery({
    queryKey: keys.mutes(localPlayerId),
    queryFn: () => mutes.list(localPlayerId),
    staleTime: 60_000,
    refetchInterval: listRetry,
  })
  const blocksQuery = useQuery({
    queryKey: keys.blockedPlayers(localPlayerId),
    queryFn: () => blocks.list(localPlayerId),
    staleTime: 60_000,
    refetchInterval: listRetry,
  })
  const hiddenIds =
    mutesQuery.data && blocksQuery.data
      ? new Set([
          ...mutesQuery.data.map(m => m.muted_id),
          ...blocksQuery.data.map(b => b.player_id),
        ])
      : null

  // Read inside the socket listener without resubscribing on every render.
  const latest = useRef({ hiddenIds, players, t })
  latest.current = { hiddenIds, players, t }

  const show = useCallback(
    (reaction: QuickReaction) => {
      if (seen.current.includes(reaction.reaction_id)) return
      seen.current = [...seen.current.slice(-(SEEN_LIMIT - 1)), reaction.reaction_id]
      const { hiddenIds, players, t } = latest.current
      if (!shouldShowReaction(reaction, sessionId, localPlayerId, hiddenIds)) return

      const sender = reaction.player_id
      setShown(prev =>
        new Map(prev).set(sender, { id: reaction.reaction_id, kind: reaction.reaction }),
      )
      const name =
        sender === localPlayerId
          ? t('game.reactions.you')
          : (players.find(p => p.id === sender)?.username ?? t('game.reactions.someone'))
      setAnnouncement({
        id: reaction.reaction_id,
        text: t('game.reactions.announce', {
          name,
          reaction: t(`game.reactions.${reaction.reaction}`),
        }),
      })

      window.clearTimeout(timers.current.get(sender))
      timers.current.set(
        sender,
        window.setTimeout(() => {
          timers.current.delete(sender)
          setShown(prev => {
            if (prev.get(sender)?.id !== reaction.reaction_id) return prev
            const next = new Map(prev)
            next.delete(sender)
            return next
          })
        }, REACTION_SHOW_MS),
      )
    },
    [sessionId, localPlayerId],
  )

  useEffect(() => {
    if (!gateway) return
    return gateway.on(event => {
      if (event.type === 'quick_reaction') show(event.payload)
    })
  }, [gateway, show])

  useEffect(() => {
    const pending = timers.current
    return () => {
      for (const id of pending.values()) window.clearTimeout(id)
      pending.clear()
    }
  }, [])

  const mutation = useMutation({
    mutationFn: (kind: QuickReactionKind) => sessions.react(sessionId, kind),
    // The WS echo can arrive late or not at all; show() drops whichever of
    // the two lands second.
    onSuccess: show,
    onError: e => toast.showError(catchToAppError(e)),
  })

  useEffect(() => {
    if (!coolingDown) return
    const id = window.setTimeout(() => setCoolingDown(false), REACTION_COOLDOWN_MS)
    return () => window.clearTimeout(id)
  }, [coolingDown])

  const sendDisabled = mutation.isPending || coolingDown
  const send = useCallback(
    (kind: QuickReactionKind) => {
      if (sendDisabled) return
      setCoolingDown(true)
      mutation.mutate(kind)
    },
    [sendDisabled, mutation.mutate],
  )

  return { shown, announcement, send, sendDisabled }
}
