import * as F from './fixtures'

// ---------------------------------------------------------------------------
// In-browser stand-in for the backend, used only by the dev page preview.
// It answers the API's GET routes with fixtures, accepts every write with an
// empty 200, and replaces WebSocket with a socket that opens and stays quiet,
// so real pages render without a server and without any code changes.
// ---------------------------------------------------------------------------

type Route = [method: string, pattern: RegExp, body: (path: string) => unknown]

const id = '[^/?]+'

export const ROUTES: Route[] = [
  ['GET', /^\/auth\/me$/, () => F.ME],
  ['GET', /^\/auth\/me\/capabilities$/, () => ({ canSeeDevtools: false })],
  ['GET', /^\/api\/v1\/games$/, () => F.currentGames()],
  ['GET', /^\/api\/v1\/bots\/profiles$/, () => F.BOT_PROFILES],
  ['GET', new RegExp(`^/api/v1/rooms/${id}/messages`), () => F.ROOM_MESSAGES],
  ['GET', new RegExp(`^/api/v1/rooms/${id}$`), () => F.currentRoom()],
  ['GET', /^\/api\/v1\/rooms(\?|$)/, () => F.ROOMS],
  [
    'GET',
    new RegExp(`^/api/v1/ratings/${id}/leaderboard`),
    () => ({
      game_id: 'rootaccess',
      entries: F.LEADERBOARD,
      total: F.LEADERBOARD.length,
    }),
  ],
  ['GET', new RegExp(`^/api/v1/players/${id}/sessions$`), () => F.currentActiveSessions()],
  ['GET', new RegExp(`^/api/v1/players/${id}/notifications`), () => F.NOTIFICATIONS],
  ['GET', new RegExp(`^/api/v1/players/${id}/dm/unread$`), () => ({ count: 2 })],
  ['GET', new RegExp(`^/api/v1/players/${id}/dm/conversations$`), () => F.DM_CONVERSATIONS],
  ['GET', new RegExp(`^/api/v1/players/${id}/dm/${id}(\\?|$)`), path => F.dmHistoryPage(path)],
  ['GET', new RegExp(`^/api/v1/players/${id}/friends/pending$`), () => F.FRIENDS_PENDING],
  ['GET', new RegExp(`^/api/v1/players/${id}/friends$`), () => F.FRIENDS],
  ['GET', new RegExp(`^/api/v1/players/${id}/friend-games$`), () => F.FRIEND_GAMES],
  ['GET', new RegExp(`^/api/v1/players/${id}/mutes$`), () => []],
  ['GET', new RegExp(`^/api/v1/players/${id}/blocks$`), () => []],
  ['GET', new RegExp(`^/api/v1/players/${id}/stats$`), () => F.STATS],
  ['GET', new RegExp(`^/api/v1/players/${id}/stats/games$`), () => F.GAME_STATS],
  ['GET', new RegExp(`^/api/v1/players/${id}/ratings/${id}/history`), () => F.RATING_HISTORY],
  ['GET', new RegExp(`^/api/v1/players/${id}/profile$`), () => F.PROFILE],
  ['GET', new RegExp(`^/api/v1/players/${id}/matches`), () => F.MATCHES],
  ['GET', new RegExp(`^/api/v1/players/${id}/achievements$`), () => F.ACHIEVEMENTS],
  [
    'GET',
    new RegExp(`^/api/v1/players/${id}/settings$`),
    () => ({
      player_id: F.ME.id,
      settings: {},
      updated_at: new Date().toISOString(),
    }),
  ],
  ['GET', /^\/api\/v1\/achievements\/definitions$/, () => F.ACHIEVEMENT_DEFINITIONS],
  ['GET', /^\/api\/v1\/presence/, () => F.PRESENCE],
  ['GET', /^\/api\/v1\/dm\/gifs\/config$/, () => ({ enabled: true })],
  ['GET', /^\/api\/v1\/dm\/gifs(\?|$)/, () => F.GIF_RESULTS],
  ['GET', /^\/api\/v1\/admin\/stats$/, () => F.ADMIN_STATS],
  ['GET', /^\/api\/v1\/admin\/players$/, () => F.ADMIN_PLAYERS],
  ['GET', /^\/api\/v1\/admin\/allowed-emails$/, () => F.ALLOWED_EMAILS],
  ['GET', /^\/api\/v1\/admin\/audit-logs/, () => F.AUDIT_LOGS],
  ['GET', /^\/api\/v1\/admin\/reports/, () => F.REPORTS],
  ['GET', /^\/api\/v1\/admin\/feedback(\?|$)/, () => F.FEEDBACK],
  ['GET', /^\/api\/v1\/admin\/dead-letters$/, () => F.DEAD_LETTERS],
]

/** Resolves a request to a fixture body, or null when no route matches. */
export function resolveMock(method: string, url: string): { status: number; body: unknown } {
  const path = url.replace(/^https?:\/\/[^/]+/, '')
  const m = method.toUpperCase()
  for (const [routeMethod, pattern, body] of ROUTES) {
    if (routeMethod === m && pattern.test(path)) return { status: 200, body: body(path) }
  }
  if (m !== 'GET') return { status: 200, body: {} }
  return { status: 404, body: { error: 'not_found' } }
}

/** A socket that opens, acknowledges room subscriptions and otherwise stays quiet. */
class QuietSocket extends EventTarget {
  static readonly CONNECTING = 0
  static readonly OPEN = 1
  static readonly CLOSING = 2
  static readonly CLOSED = 3
  readonly CONNECTING = 0
  readonly OPEN = 1
  readonly CLOSING = 2
  readonly CLOSED = 3
  readyState = 0
  url: string
  protocol = ''
  extensions = ''
  binaryType: BinaryType = 'blob'
  bufferedAmount = 0
  onopen: ((ev: Event) => void) | null = null
  onclose: ((ev: CloseEvent) => void) | null = null
  onmessage: ((ev: MessageEvent) => void) | null = null
  onerror: ((ev: Event) => void) | null = null

  constructor(url: string | URL) {
    super()
    this.url = String(url)
    window.setTimeout(() => {
      this.readyState = 1
      const ev = new Event('open')
      this.onopen?.(ev)
      this.dispatchEvent(ev)
    }, 30)
  }

  /** Acknowledges room subscriptions the way the gateway does; ignores the rest. */
  send(data: string) {
    let msg: { action?: string; room_id?: string } = {}
    try {
      msg = JSON.parse(data)
    } catch {
      return
    }
    if (msg.action !== 'subscribe_room') return
    window.setTimeout(() => {
      const ev = new MessageEvent('message', {
        data: JSON.stringify({ type: 'room_subscribed', payload: { room_id: msg.room_id } }),
      })
      this.onmessage?.(ev)
      this.dispatchEvent(ev)
    }, 30)
  }

  close() {
    this.readyState = 3
    const ev = new CloseEvent('close', { code: 1000 })
    this.onclose?.(ev)
    this.dispatchEvent(ev)
  }
}

/** Installs the mock backend. Returns a function that restores the real one. */
export function installMockServer(): () => void {
  const realFetch = window.fetch
  const RealSocket = window.WebSocket

  window.fetch = async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
    const method = init?.method ?? (input instanceof Request ? input.method : 'GET')
    const isApp = /^(https?:\/\/[^/]+)?\/(api|auth)\//.test(url)
    if (!isApp) return realFetch(input, init)
    const { status, body } = resolveMock(method, url)
    return new Response(JSON.stringify(body), {
      status,
      headers: { 'Content-Type': 'application/json' },
    })
  }
  window.WebSocket = QuietSocket as unknown as typeof WebSocket

  return () => {
    window.fetch = realFetch
    window.WebSocket = RealSocket
  }
}
