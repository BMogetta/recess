import { randomUUID } from 'node:crypto'
import { McpServer } from '@modelcontextprotocol/sdk/server/mcp.js'
import { z } from 'zod'
import { type ApiClient, errorResult, type ToolResult, textResult } from './client.js'
import { describeMoves, GAME_MOVES } from './moves.js'

export type ServerOptions = {
  // New Idempotency-Key values; injected so tests can assert them.
  newKey?: () => string
  // Root the move docs are read from; defaults to the repo root.
  repoRoot?: string
}

const INSTRUCTIONS = `Plays recess games against the local test stack (make up-test, make seed-test) as a seeded test player.
A play-test without a browser: create_room (solo, or add_bot for opponents), start_game, ready, then loop get_session and apply_move until session.finished_at is set.
describe_moves tells the payloads of each game. In a simultaneous phase (get_session answers phase) pass phase.phase_id to apply_move.
Errors come back as { status, retry_after_secs?, body }: wait retry_after_secs before retrying a 429.
status shows who the server acts as; login_as switches to another seeded player.`

const GAME_IDS = Object.keys(GAME_MOVES)

// Builds the MCP server with every recess tool. Tools that take an optional
// player default to the player the client acts as.
export function createServer(api: ApiClient, opts: ServerOptions = {}): McpServer {
  const newKey = opts.newKey ?? randomUUID
  const server = new McpServer({ name: 'recess-game', version: '0.1.0' }, { instructions: INSTRUCTIONS })

  const enc = encodeURIComponent
  const post = (body: unknown, idempotencyKey?: string): RequestInit => ({
    method: 'POST',
    body: JSON.stringify(body),
    ...(idempotencyKey ? { headers: { 'idempotency-key': idempotencyKey } } : {}),
  })
  // The player a tool targets, or an error result when none resolves.
  const withPlayer = async (playerId: string | undefined, run: (id: string) => Promise<ToolResult>) => {
    let id: string
    try {
      id = playerId ?? api.currentPlayer()
    } catch (e) {
      return errorResult({ error: e instanceof Error ? e.message : String(e) })
    }
    return run(id)
  }
  const query = (params: Record<string, number | undefined>): string => {
    const q = new URLSearchParams()
    for (const [k, v] of Object.entries(params)) if (v !== undefined) q.set(k, String(v))
    const s = q.toString()
    return s ? `?${s}` : ''
  }
  const playerArg = z
    .string()
    .optional()
    .describe('Player UUID; defaults to the player this server acts as')

  // --- Identity --------------------------------------------------------------

  server.tool(
    'status',
    'Shows the base URL, the player the tools act as, whether it is signed in, and the /auth/me answer (which also checks the stack is reachable). Signs in if needed.',
    {},
    async () => {
      const me = await api.callApi('/auth/me')
      const state = api.state()
      return {
        content: [
          {
            type: 'text',
            text: JSON.stringify({ ...state, me: JSON.parse(safeJson(me.content[0]?.text)) }, null, 2),
          },
        ],
        ...(me.isError ? { isError: true } : {}),
      }
    },
  )

  server.tool(
    'login_as',
    'Switches every later tool call to another seeded test player and signs in as them. Use it to play a second seat of the same room, or an admin (player28_id).',
    {
      player: z
        .string()
        .describe('A player UUID, or a key of frontend/tests/e2e/.players.json ("player2_id", or "player2" for short)'),
    },
    async ({ player }) => {
      try {
        await api.loginAs(player)
      } catch (e) {
        return errorResult({ error: e instanceof Error ? e.message : String(e) })
      }
      return api.callApi('/auth/me')
    },
  )

  // --- Games and moves -------------------------------------------------------

  server.tool(
    'list_games',
    'Lists every game registered on the server (id, min/max players, solo support, etc.).',
    {},
    async () => api.callApi('/api/v1/games'),
  )

  server.tool(
    'describe_moves',
    'Describes the move payloads of a game for apply_move: example payloads, notes, the "Legal actions" rules section of its docs/games file and the path of the JSON schema of its state (the state get_session answers).',
    {
      game_id: z.enum(GAME_IDS as [string, ...string[]]),
      include_state_schema: z.boolean().optional().describe('Also return the state JSON schema (several KB)'),
    },
    async ({ game_id, include_state_schema }) => {
      try {
        return textResult(
          describeMoves(game_id, { repoRoot: opts.repoRoot, includeStateSchema: include_state_schema }),
        )
      } catch (e) {
        return errorResult({ error: e instanceof Error ? e.message : String(e) })
      }
    },
  )

  server.tool(
    'list_bot_profiles',
    'Lists the bot profiles add_bot accepts.',
    {},
    async () => api.callApi('/api/v1/bots/profiles'),
  )

  // --- Rooms -----------------------------------------------------------------

  server.tool(
    'create_room',
    'Creates a room owned by the current player and returns { room, players, settings }. solo creates a one-seat private room for games with solo support; otherwise add bots or have other players join by room code.',
    {
      game_id: z.string().describe('e.g. "rootaccess"; see list_games'),
      solo: z.boolean().optional(),
      turn_timeout_secs: z.number().int().min(5).optional().describe('Ignored for solo rooms'),
    },
    async args => api.callApi('/api/v1/rooms', post(args, newKey())),
  )

  server.tool(
    'get_room',
    'Fetches a room: players, settings, and active_session_id once a game started.',
    { room_id: z.string() },
    async ({ room_id }) => api.callApi(`/api/v1/rooms/${enc(room_id)}`),
  )

  server.tool(
    'join_room',
    'Joins a room by its code as the current player.',
    { code: z.string().min(1) },
    async ({ code }) => api.callApi('/api/v1/rooms/join', post({ code }, newKey())),
  )

  server.tool(
    'leave_room',
    'Leaves a room as the current player.',
    { room_id: z.string() },
    async ({ room_id }) => api.callApi(`/api/v1/rooms/${enc(room_id)}/leave`, post({})),
  )

  server.tool(
    'add_bot',
    'Adds a bot to a room the current player owns.',
    {
      room_id: z.string(),
      profile: z.enum(['easy', 'medium', 'hard', 'aggressive']).optional(),
    },
    async ({ room_id, profile }) =>
      api.callApi(`/api/v1/rooms/${enc(room_id)}/bots`, post(profile ? { profile } : {})),
  )

  server.tool(
    'start_game',
    'Starts the game of a room the current player owns and returns the session. Then call ready with the session id.',
    { room_id: z.string() },
    async ({ room_id }) => api.callApi(`/api/v1/rooms/${enc(room_id)}/start`, post({})),
  )

  // --- Sessions --------------------------------------------------------------

  server.tool(
    'ready',
    'Marks the current player ready for a session. The first turn starts once every human player is ready; bots are ready on their own.',
    { session_id: z.string() },
    async ({ session_id }) => api.callApi(`/api/v1/sessions/${enc(session_id)}/ready`, { method: 'POST' }),
  )

  server.tool(
    'get_session',
    "Fetches a session: session (move_count, finished_at, ...), the state as the current player sees it, result once finished, and phase during a simultaneous phase.",
    { session_id: z.string().describe('UUID of the session') },
    async ({ session_id }) => api.callApi(`/api/v1/sessions/${enc(session_id)}`),
  )

  server.tool(
    'apply_move',
    'Submits a move as the current player. The payload is game-specific: call describe_moves first. Each call sends a new Idempotency-Key unless idempotency_key is given: to retry a move whose answer was lost, pass the key the failed call returned.',
    {
      session_id: z.string(),
      payload: z.record(z.string(), z.unknown()).describe('Move payload, game-specific (describe_moves)'),
      phase: z
        .number()
        .int()
        .min(0)
        .optional()
        .describe('phase.phase_id from get_session during a simultaneous phase; omit otherwise'),
      idempotency_key: z.string().min(1).max(255).optional(),
    },
    async ({ session_id, payload, phase, idempotency_key }) => {
      const key = idempotency_key ?? newKey()
      const res = await api.callApi(
        `/api/v1/sessions/${enc(session_id)}/move`,
        post(phase === undefined ? { payload } : { payload, phase }, key),
      )
      return res.isError ? withField(res, 'idempotency_key', key) : res
    },
  )

  server.tool(
    'surrender',
    'Surrenders a session as the current player. Ends the game immediately.',
    { session_id: z.string() },
    async ({ session_id }) => api.callApi(`/api/v1/sessions/${enc(session_id)}/surrender`, post({})),
  )

  server.tool(
    'rematch',
    'Votes for a rematch of a finished session. Answers { votes, total_players }; the new session starts once every player voted (bots vote on their own).',
    { session_id: z.string() },
    async ({ session_id }) => api.callApi(`/api/v1/sessions/${enc(session_id)}/rematch`, post({})),
  )

  server.tool(
    'get_session_history',
    'Lists the moves of a session in order, as the current player may see them (for replays and checking what bots did).',
    {
      session_id: z.string(),
      limit: z.number().int().min(1).max(200).optional(),
      offset: z.number().int().min(0).optional(),
    },
    async ({ session_id, limit, offset }) =>
      api.callApi(`/api/v1/sessions/${enc(session_id)}/history${query({ limit, offset })}`),
  )

  server.tool(
    'get_session_events',
    'Lists the event log of a session (moves, reveals, timeouts, the end), as the current player may see it.',
    { session_id: z.string() },
    async ({ session_id }) => api.callApi(`/api/v1/sessions/${enc(session_id)}/events`),
  )

  server.tool(
    'list_player_sessions',
    "Lists active sessions for a player. Another player's sessions need a manager or owner account (403 otherwise).",
    { player_id: playerArg },
    async ({ player_id }) => withPlayer(player_id, id => api.callApi(`/api/v1/players/${enc(id)}/sessions`)),
  )

  server.tool(
    'list_player_matches',
    'Lists the finished matches of a player, newest first.',
    {
      player_id: playerArg,
      limit: z.number().int().min(1).max(100).optional(),
      offset: z.number().int().min(0).optional(),
    },
    async ({ player_id, limit, offset }) =>
      withPlayer(player_id, id => api.callApi(`/api/v1/players/${enc(id)}/matches${query({ limit, offset })}`)),
  )

  server.tool(
    'get_player_stats',
    'Fetches the stats of a player: totals, or one entry per game with by_game.',
    { player_id: playerArg, by_game: z.boolean().optional() },
    async ({ player_id, by_game }) =>
      withPlayer(player_id, id => api.callApi(`/api/v1/players/${enc(id)}/stats${by_game ? '/games' : ''}`)),
  )

  // --- Ranked queue (match-service) ------------------------------------------

  server.tool(
    'queue_join',
    'Joins the ranked matchmaking queue as the current player. 429 answers carry retry_after_secs (cooldown).',
    {},
    async () => api.callApi('/api/v1/queue', { method: 'POST' }),
  )

  server.tool(
    'queue_leave',
    'Leaves the ranked matchmaking queue.',
    {},
    async () => api.callApi('/api/v1/queue', { method: 'DELETE' }),
  )

  server.tool(
    'queue_status',
    'The current player\'s queue state: idle, queued, match_found (with match_id and expires_in_secs) or resolving.',
    {},
    async () => api.callApi('/api/v1/queue/status'),
  )

  server.tool(
    'queue_accept',
    'Accepts a match proposal (match_id from queue_status).',
    { match_id: z.string().min(1) },
    async ({ match_id }) => api.callApi('/api/v1/queue/accept', post({ match_id })),
  )

  server.tool(
    'queue_decline',
    'Declines a match proposal (match_id from queue_status). Repeated declines lead to a queue cooldown.',
    { match_id: z.string().min(1) },
    async ({ match_id }) => api.callApi('/api/v1/queue/decline', post({ match_id })),
  )

  // --- Debug (ALLOW_DEBUG_SCENARIOS) -----------------------------------------

  server.tool(
    'list_scenarios',
    'Lists debug scenario fixtures available for a game. Requires the server to run with ALLOW_DEBUG_SCENARIOS=true (auto-true in dev).',
    { game_id: z.string().describe('e.g. "rootaccess"') },
    async ({ game_id }) => api.callApi(`/api/v1/games/${enc(game_id)}/scenarios`),
  )

  server.tool(
    'load_scenario',
    'Applies a named scenario fixture to an active session. Cancels timers, broadcasts the new state to connected clients, and wakes the bot if the loaded state hands the turn to one.',
    {
      session_id: z.string(),
      scenario_id: z.string().describe('ID returned by list_scenarios (e.g. "firewall_standoff")'),
    },
    async ({ session_id, scenario_id }) =>
      api.callApi(`/api/v1/sessions/${enc(session_id)}/debug/load-scenario`, post({ scenario_id })),
  )

  server.tool(
    'load_state',
    "Replaces a session's state with raw JSON (escape hatch when no fixture fits). The value must parse as an engine.GameState: { current_player_id, data: {...} }.",
    {
      session_id: z.string(),
      state: z
        .record(z.string(), z.unknown())
        .describe('Full engine.GameState payload, same shape as get_session().state'),
    },
    async ({ session_id, state }) =>
      api.callApi(`/api/v1/sessions/${enc(session_id)}/debug/load-state`, post({ state })),
  )

  return server
}

function safeJson(text: string | undefined): string {
  if (text === undefined) return 'null'
  try {
    JSON.parse(text)
    return text
  } catch {
    return JSON.stringify(text)
  }
}

// Adds a field to the JSON object of an error result.
function withField(res: ToolResult, key: string, value: unknown): ToolResult {
  let data: unknown
  try {
    data = JSON.parse(res.content[0]?.text ?? '')
  } catch {
    data = { body: res.content[0]?.text }
  }
  if (typeof data !== 'object' || data === null || Array.isArray(data)) data = { body: data }
  return errorResult({ ...(data as Record<string, unknown>), [key]: value })
}
