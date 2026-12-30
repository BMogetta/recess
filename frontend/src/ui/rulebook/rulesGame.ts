import { useQueryClient } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { keys } from '@/lib/queryClient'
import type { GetRoomResponse, GetSessionResponse } from '@/lib/schema-generated.zod'
import { useRoomStore } from '@/stores/roomStore'

/** sessionStorage key for the last game whose rules were viewed. */
export const RULES_LAST_GAME_KEY = 'recess.rules.lastGame'

export interface ContextLookups {
  /** Game id of a session the client already loaded, if any. */
  session: (sessionId: string) => string | undefined
  /** Game id of a room the client already loaded, if any. */
  room: (roomId: string) => string | undefined
}

/**
 * Game the current page is about: `/game/:sessionId` and
 * `/sessions/:sessionId/history` resolve through the session, `/rooms/:roomId`
 * through the room. Other pages have none.
 */
export function contextGameIdFromPath(
  pathname: string,
  lookups: ContextLookups,
): string | undefined {
  const game = /^\/game\/([^/]+)\/?$/.exec(pathname)
  if (game) return lookups.session(decodeURIComponent(game[1]))
  const history = /^\/sessions\/([^/]+)\/history\/?$/.exec(pathname)
  if (history) return lookups.session(decodeURIComponent(history[1]))
  const room = /^\/rooms\/([^/]+)\/?$/.exec(pathname)
  if (room) return lookups.room(decodeURIComponent(room[1]))
  return undefined
}

/**
 * Which game the rulebook opens on: the game being played or set up on the
 * current page, else the last one viewed this browser session, else the
 * first listed. Ids without rules are skipped.
 */
export function pickRulesGame({
  available,
  contextGameId,
  lastViewed,
}: {
  available: readonly string[]
  contextGameId?: string | null
  lastViewed?: string | null
}): string | undefined {
  if (contextGameId && available.includes(contextGameId)) return contextGameId
  if (lastViewed && available.includes(lastViewed)) return lastViewed
  return available[0]
}

export function readLastRulesGame(): string | null {
  try {
    return window.sessionStorage.getItem(RULES_LAST_GAME_KEY)
  } catch {
    return null
  }
}

export function rememberRulesGame(gameId: string) {
  try {
    window.sessionStorage.setItem(RULES_LAST_GAME_KEY, gameId)
  } catch {
    // Storage blocked (private mode, quota): the default just falls back.
  }
}

/** Game id of the current page (game, replay or room), from loaded data. */
export function useRulesContextGameId(): string | undefined {
  const pathname = useRouterState({ select: s => s.location.pathname })
  const qc = useQueryClient()
  const roomView = useRoomStore(s => s.view)
  return contextGameIdFromPath(pathname, {
    session: id => qc.getQueryData<GetSessionResponse>(keys.session(id))?.session?.game_id,
    room: id =>
      roomView?.room.id === id
        ? roomView.room.game_id
        : qc.getQueryData<GetRoomResponse>(keys.room(id))?.room?.game_id,
  })
}
