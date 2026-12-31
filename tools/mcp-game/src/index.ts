// MCP server exposing recess game-server operations as callable tools.
// Consumes the same HTTP API the frontend does, authenticated via the
// TEST_MODE-only /auth/test-login endpoint (cookie-based). Intended for
// local dev only: do not point it at production.

import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { StdioServerTransport } from '@modelcontextprotocol/sdk/server/stdio.js'
import { createApiClient } from './client.js'
import { createServer } from './server.js'

const BASE_URL = process.env.RECESS_BASE_URL ?? 'http://localhost'

function fail(message: string): never {
  console.error(message)
  process.exit(1)
}

function readSeed(candidates: string[]): { path: string; raw: string } | undefined {
  for (const path of candidates) {
    try {
      return { path, raw: readFileSync(path, 'utf8') }
    } catch {
      /* try next */
    }
  }
  return undefined
}

// Resolve the player UUID in this order:
// 1. RECESS_PLAYER_ID env var (explicit override).
// 2. RECESS_PLAYER_KEY (e.g. "player1_id") looked up in the seed JSON.
// 3. player1_id in frontend/tests/e2e/.players.json (written by
//    `make seed-test`), so zero config works after seeding.
function resolvePlayerId(): string {
  if (process.env.RECESS_PLAYER_ID) return process.env.RECESS_PLAYER_ID

  // The MCP is spawned from the repo via Claude Code, so cwd is usually the
  // repo root, but also resolve relative to this file to be robust.
  const candidates = [
    resolve(process.cwd(), 'frontend/tests/e2e/.players.json'),
    resolve(import.meta.dirname, '../../../frontend/tests/e2e/.players.json'),
  ]
  const seedFile = readSeed(candidates)
  if (!seedFile) {
    fail(
      'Could not resolve a player UUID. Either set RECESS_PLAYER_ID explicitly, or ' +
        `run \`make seed-test\` so ${candidates[0]} exists.`,
    )
  }
  let seed: unknown
  try {
    seed = JSON.parse(seedFile.raw)
  } catch {
    // An interrupted `make seed-test` leaves an empty or truncated file.
    fail(`Seed file ${seedFile.path} is not valid JSON. Re-run \`make seed-test\`.`)
  }
  if (typeof seed !== 'object' || seed === null) {
    fail(`Seed file ${seedFile.path} is not a JSON object.`)
  }
  const key = process.env.RECESS_PLAYER_KEY ?? 'player1_id'
  const id: unknown = new Map<string, unknown>(Object.entries(seed)).get(key)
  if (typeof id !== 'string' || id === '') {
    fail(`Seed file ${seedFile.path} has no key "${key}". Known keys: ${Object.keys(seed).join(', ')}`)
  }
  return id
}

const playerId = resolvePlayerId()
const api = createApiClient({ baseUrl: BASE_URL })

await api.login(playerId)

await createServer(api, playerId).connect(new StdioServerTransport())
