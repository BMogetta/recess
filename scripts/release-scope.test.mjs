// Runs the `PR release scope` script of .github/workflows/pr-title.yml
// against a mocked GitHub API. The script stays inline in the workflow (the
// job has no checkout), so the test extracts it from the YAML.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

const root = new URL('../', import.meta.url)

function extractScript() {
  const lines = readFileSync(new URL('.github/workflows/pr-title.yml', root), 'utf8').split('\n')
  const job = lines.findIndex(l => l.trim() === 'name: PR release scope')
  assert.ok(job >= 0, 'release scope job not found')
  const start = lines.findIndex((l, i) => i > job && l.trim() === 'script: |')
  assert.ok(start >= 0, 'release scope script not found')
  const indent = lines[start + 1].match(/^ */)[0].length
  const body = []
  for (const line of lines.slice(start + 1)) {
    if (line.trim() !== '' && line.match(/^ */)[0].length < indent) break
    body.push(line.slice(indent))
  }
  return body.join('\n')
}

const AsyncFunction = (async () => {}).constructor
const script = new AsyncFunction('github', 'context', 'core', extractScript())

const realMap = JSON.parse(readFileSync(new URL('.github/schema-consumers.json', root), 'utf8'))

// run executes the script for a PR and returns { failed, info }. maps holds
// the consumers file per ref ('base' or 'head'); a missing entry is a 404.
async function run({ title = 'fix(x): y', labels = [], files, maps = { base: realMap, head: realMap } }) {
  const listed = files.map(f => (typeof f === 'string' ? { filename: f } : f))
  const pr = {
    title,
    labels: labels.map(name => ({ name })),
    changed_files: listed.length,
    base: { ref: 'main' },
    head: { sha: 'headsha' },
  }
  const out = { failed: null, info: [] }
  const github = {
    rest: {
      pulls: { get: async () => ({ data: pr }), listFiles: 'listFiles' },
      repos: {
        getContent: async ({ owner, repo, path, ref }) => {
          assert.deepEqual([owner, repo, path], ['o', 'r', '.github/schema-consumers.json'])
          assert.ok(['main', 'headsha'].includes(ref), `unexpected ref ${ref}`)
          const map = maps[ref === 'main' ? 'base' : 'head']
          if (!map) throw Object.assign(new Error('Not Found'), { status: 404 })
          return { data: { content: Buffer.from(JSON.stringify(map)).toString('base64') } }
        },
      },
    },
    paginate: async fn => {
      assert.equal(fn, 'listFiles')
      return listed
    },
  }
  const context = { repo: { owner: 'o', repo: 'r' }, payload: { pull_request: { number: 1 } } }
  const core = {
    info: m => out.info.push(m),
    setFailed: m => {
      out.failed = m
    },
  }
  await script(github, context, core)
  return out
}

test('the committed map has user-service reading defs/game_id.json', () => {
  assert.ok(realMap.services['user-service'].includes('defs/game_id.json'))
})

test('types that do not release are not checked', async () => {
  const out = await run({ title: 'chore: y', files: ['shared/schemas/defs/game_id.json'] })
  assert.equal(out.failed, null)
})

test('a schema change fails naming each reader it does not change', async () => {
  const out = await run({
    files: ['shared/schemas/defs/game_id.json', 'services/game-server/games/registry.go'],
  })
  assert.match(out.failed, /user-service: defs\/game_id\.json/)
  assert.doesNotMatch(out.failed, /game-server:/)
})

test('a schema change passes when every reader changes', async () => {
  const out = await run({
    files: ['shared/schemas/defs/game_id.json', 'services/user-service/internal/api/profile_rules_test.go'],
  })
  assert.equal(out.failed, null)
})

test('a $ref target counts for the services that read the referring schema', async () => {
  const out = await run({ files: ['shared/schemas/defs/avatar_spec.json', 'services/user-service/x.go'] })
  assert.match(out.failed, /chat-service/)
  assert.match(out.failed, /game-server/)
  assert.match(out.failed, /rating-service/)
  assert.doesNotMatch(out.failed, /user-service:/)
})

test('the shared-no-release label opts out', async () => {
  const out = await run({ labels: ['shared-no-release'], files: ['shared/schemas/defs/game_id.json'] })
  assert.equal(out.failed, null)
})

test('a schema no service reads needs no service', async () => {
  const out = await run({ files: ['shared/schemas/add_bot.response.json', 'frontend/src/lib/schema-generated.zod.ts'] })
  assert.equal(out.failed, null)
})

test('shared Go code still needs some service', async () => {
  assert.match((await run({ files: ['shared/redis/redis.go'] })).failed, /Go code under shared/)
  assert.equal((await run({ files: ['shared/redis/redis_test.go'] })).failed, null)
  assert.equal((await run({ files: ['shared/redis/redis.go', 'services/ws-gateway/x.go'] })).failed, null)
})

test('the old path of a renamed schema counts', async () => {
  const out = await run({
    files: [{ filename: 'shared/schemas/defs/game_ids.json', previous_filename: 'shared/schemas/defs/game_id.json' }],
  })
  assert.match(out.failed, /user-service/)
})

test('a reader only the PR head lists counts, and so does one only the base lists', async () => {
  const head = { services: { 'match-service': ['defs/new.json'] } }
  const base = { services: { 'auth-service': ['defs/new.json'] } }
  const out = await run({ files: ['shared/schemas/defs/new.json'], maps: { base, head } })
  assert.match(out.failed, /match-service/)
  assert.match(out.failed, /auth-service/)
  const headOnly = await run({ files: ['shared/schemas/defs/new.json'], maps: { head } })
  assert.match(headOnly.failed, /match-service/)
})

test('a map the PR deletes, missing on the base too, fails closed when schemas change', async () => {
  const removed = { filename: '.github/schema-consumers.json', status: 'removed' }
  const out = await run({ files: ['shared/schemas/defs/game_id.json', removed], maps: {} })
  assert.match(out.failed, /schema-consumers\.json is missing/)
  assert.equal((await run({ files: ['docs/x.md'], maps: {} })).failed, null)
})

test('an unreadable head map fails instead of falling back to the base map', async () => {
  const out = await run({ files: ['shared/schemas/defs/game_id.json', 'services/user-service/x.go'], maps: { base: realMap } })
  assert.match(out.failed, /Could not read .* at the PR head/)
})
