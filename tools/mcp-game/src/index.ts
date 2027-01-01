// MCP server exposing recess game-server operations as callable tools.
// Consumes the same HTTP API the frontend does, authenticated via the
// TEST_MODE-only /auth/test-login endpoint (cookie-based). Intended for
// local dev only: do not point it at production.
//
// The transport connects before anything touches the stack or the seed
// file: the first tool call signs in, and a failure there is a tool error,
// not a dead server.

import { StdioServerTransport } from '@modelcontextprotocol/sdk/server/stdio.js'
import { createApiClient } from './client.js'
import { createPlayerResolver } from './player.js'
import { createServer } from './server.js'

const api = createApiClient({
  baseUrl: process.env.RECESS_BASE_URL ?? 'http://localhost',
  players: createPlayerResolver(),
})

await createServer(api).connect(new StdioServerTransport())
