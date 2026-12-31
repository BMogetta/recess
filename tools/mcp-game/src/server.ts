import { McpServer } from '@modelcontextprotocol/sdk/server/mcp.js'
import { z } from 'zod'
import type { ApiClient } from './client.js'

// Builds the MCP server with every recess tool. `playerId` is the
// authenticated player, the default for tools that take an optional player.
export function createServer(api: ApiClient, playerId: string): McpServer {
  const server = new McpServer({ name: 'recess-game', version: '0.1.0' })

  server.tool(
    'list_games',
    'Lists every game registered on the server (id, min/max players, etc.).',
    {},
    async () => api.callApi('/api/v1/games'),
  )

  server.tool(
    'list_scenarios',
    'Lists debug scenario fixtures available for a game. Requires the server to run with ALLOW_DEBUG_SCENARIOS=true (auto-true in dev).',
    { game_id: z.string().describe('e.g. "rootaccess"') },
    async ({ game_id }) => api.callApi(`/api/v1/games/${encodeURIComponent(game_id)}/scenarios`),
  )

  server.tool(
    'get_session',
    'Fetches a session by id — includes current state, players, phase, move count.',
    { session_id: z.string().describe('UUID of the session') },
    async ({ session_id }) => api.callApi(`/api/v1/sessions/${encodeURIComponent(session_id)}`),
  )

  server.tool(
    'load_scenario',
    'Applies a named scenario fixture to an active session. Cancels timers, broadcasts the new state to connected clients, and wakes the bot if the loaded state hands the turn to one.',
    {
      session_id: z.string(),
      scenario_id: z.string().describe('ID returned by list_scenarios (e.g. "firewall_standoff")'),
    },
    async ({ session_id, scenario_id }) =>
      api.callApi(`/api/v1/sessions/${encodeURIComponent(session_id)}/debug/load-scenario`, {
        method: 'POST',
        body: JSON.stringify({ scenario_id }),
      }),
  )

  server.tool(
    'load_state',
    'Replaces a session\'s state with raw JSON (escape hatch when no fixture fits). The value must parse as an engine.GameState — { current_player_id, data: {...} }.',
    {
      session_id: z.string(),
      state: z
        .record(z.string(), z.unknown())
        .describe('Full engine.GameState payload — same shape as get_session().state'),
    },
    async ({ session_id, state }) =>
      api.callApi(`/api/v1/sessions/${encodeURIComponent(session_id)}/debug/load-state`, {
        method: 'POST',
        body: JSON.stringify({ state }),
      }),
  )

  server.tool(
    'apply_move',
    'Submits a move on behalf of the authenticated player. Payload shape is game-specific — for rootaccess, { card: string, target_player_id?: uuid, guess?: card }.',
    {
      session_id: z.string(),
      payload: z.record(z.string(), z.unknown()).describe('Move payload — game-specific'),
    },
    async ({ session_id, payload }) =>
      api.callApi(`/api/v1/sessions/${encodeURIComponent(session_id)}/move`, {
        method: 'POST',
        body: JSON.stringify({ payload }),
      }),
  )

  server.tool(
    'surrender',
    'Surrenders a session on behalf of the authenticated player. Ends the game immediately.',
    { session_id: z.string() },
    async ({ session_id }) =>
      api.callApi(`/api/v1/sessions/${encodeURIComponent(session_id)}/surrender`, {
        method: 'POST',
        body: JSON.stringify({}),
      }),
  )

  server.tool(
    'list_player_sessions',
    'Lists active sessions for a player. Defaults to the authenticated player. Another player\'s sessions need a manager or owner account (403 otherwise).',
    {
      player_id: z
        .string()
        .optional()
        .describe('Defaults to the authenticated player; another player needs a manager or owner account'),
    },
    async ({ player_id }) =>
      api.callApi(`/api/v1/players/${encodeURIComponent(player_id ?? playerId)}/sessions`),
  )

  return server
}
