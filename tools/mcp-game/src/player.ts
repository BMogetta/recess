// Resolves which test player the MCP signs in as. Everything here runs on
// demand, not at startup, so the server comes up even before `make
// seed-test` has written the seed file, and a later seed is picked up
// without a restart.

import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

export type PlayerResolverOptions = {
  env?: NodeJS.ProcessEnv
  // Seed file candidates, tried in order. Defaults to the e2e seed written
  // by `make seed-test`, from the cwd (the repo root when Claude Code spawns
  // the server) and from this file.
  seedPaths?: string[]
  readFile?: (path: string) => string
}

export type PlayerResolver = {
  // The default player: RECESS_PLAYER_ID, else RECESS_PLAYER_KEY (default
  // player1_id) in the seed file. Throws with a message that says what to do.
  defaultPlayer(): string
  // A player by UUID or by seed key ("player3_id", or "player3" for short).
  resolve(ref: string): string
}

export function defaultSeedPaths(): string[] {
  return [
    resolve(process.cwd(), 'frontend/tests/e2e/.players.json'),
    resolve(import.meta.dirname, '../../../frontend/tests/e2e/.players.json'),
  ]
}

export function createPlayerResolver(opts: PlayerResolverOptions = {}): PlayerResolver {
  const env = opts.env ?? process.env
  const seedPaths = opts.seedPaths ?? defaultSeedPaths()
  const readFile = opts.readFile ?? ((path: string) => readFileSync(path, 'utf8'))

  function readSeed(): Map<string, unknown> {
    let found: { path: string; raw: string } | undefined
    for (const path of seedPaths) {
      try {
        found = { path, raw: readFile(path) }
        break
      } catch {
        /* try the next candidate */
      }
    }
    if (!found) {
      throw new Error(
        `No seed file at ${seedPaths[0]}. Run \`make seed-test\` (after \`make up-test\`), ` +
          'or set RECESS_PLAYER_ID to a seeded test player UUID.',
      )
    }
    let seed: unknown
    try {
      seed = JSON.parse(found.raw)
    } catch {
      // An interrupted `make seed-test` leaves an empty or truncated file.
      throw new Error(`Seed file ${found.path} is not valid JSON. Re-run \`make seed-test\`.`)
    }
    if (typeof seed !== 'object' || seed === null || Array.isArray(seed)) {
      throw new Error(`Seed file ${found.path} is not a JSON object.`)
    }
    return new Map(Object.entries(seed))
  }

  function fromSeed(key: string): string {
    const seed = readSeed()
    for (const candidate of [key, `${key}_id`]) {
      const id = seed.get(candidate)
      if (typeof id === 'string' && UUID_RE.test(id)) return id
    }
    const keys = [...seed.keys()].filter(k => k.endsWith('_id'))
    throw new Error(`The seed has no player "${key}". Known keys: ${keys.join(', ')}`)
  }

  function resolvePlayer(ref: string): string {
    const trimmed = ref.trim()
    if (UUID_RE.test(trimmed)) return trimmed
    return fromSeed(trimmed)
  }

  return {
    defaultPlayer() {
      if (env.RECESS_PLAYER_ID) return resolvePlayer(env.RECESS_PLAYER_ID)
      return fromSeed(env.RECESS_PLAYER_KEY ?? 'player1_id')
    },
    resolve: resolvePlayer,
  }
}
