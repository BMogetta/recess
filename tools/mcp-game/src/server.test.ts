import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { test } from 'node:test'
import { GAME_MOVES } from './moves.js'
import {
  apiClient,
  connect,
  isLogin,
  json,
  PLAYER_ID,
  PLAYER2_ID,
  resultJson,
  resultText,
  stack,
} from './test-helpers.js'

const REPO_ROOT = resolve(import.meta.dirname, '../../..')

test('lists every tool', async () => {
  const client = await connect(apiClient(stack().fetch))
  const { tools } = await client.listTools()
  assert.deepEqual(tools.map(t => t.name).sort(), [
    'add_bot',
    'apply_move',
    'create_room',
    'describe_moves',
    'get_player_stats',
    'get_room',
    'get_session',
    'get_session_events',
    'get_session_history',
    'join_room',
    'leave_room',
    'list_bot_profiles',
    'list_games',
    'list_player_matches',
    'list_player_sessions',
    'list_scenarios',
    'load_scenario',
    'load_state',
    'login_as',
    'queue_accept',
    'queue_decline',
    'queue_join',
    'queue_leave',
    'queue_status',
    'ready',
    'rematch',
    'start_game',
    'status',
    'surrender',
  ])
})

// Each tool's request: method, path and JSON body (null for none).
const REQUESTS: Array<[string, Record<string, unknown>, string, string, unknown]> = [
  ['list_games', {}, 'GET', '/api/v1/games', null],
  ['list_bot_profiles', {}, 'GET', '/api/v1/bots/profiles', null],
  ['create_room', { game_id: 'rootaccess', solo: true }, 'POST', '/api/v1/rooms', { game_id: 'rootaccess', solo: true }],
  ['get_room', { room_id: 'r/1' }, 'GET', '/api/v1/rooms/r%2F1', null],
  ['join_room', { code: 'ABCD' }, 'POST', '/api/v1/rooms/join', { code: 'ABCD' }],
  ['leave_room', { room_id: 'r1' }, 'POST', '/api/v1/rooms/r1/leave', {}],
  ['add_bot', { room_id: 'r1', profile: 'hard' }, 'POST', '/api/v1/rooms/r1/bots', { profile: 'hard' }],
  ['add_bot', { room_id: 'r1' }, 'POST', '/api/v1/rooms/r1/bots', {}],
  ['start_game', { room_id: 'r1' }, 'POST', '/api/v1/rooms/r1/start', {}],
  ['ready', { session_id: 's1' }, 'POST', '/api/v1/sessions/s1/ready', null],
  ['get_session', { session_id: 'a/b c' }, 'GET', '/api/v1/sessions/a%2Fb%20c', null],
  ['surrender', { session_id: 's1' }, 'POST', '/api/v1/sessions/s1/surrender', {}],
  ['rematch', { session_id: 's1' }, 'POST', '/api/v1/sessions/s1/rematch', {}],
  ['get_session_history', { session_id: 's1' }, 'GET', '/api/v1/sessions/s1/history', null],
  ['get_session_history', { session_id: 's1', limit: 10, offset: 20 }, 'GET', '/api/v1/sessions/s1/history?limit=10&offset=20', null],
  ['get_session_events', { session_id: 's1' }, 'GET', '/api/v1/sessions/s1/events', null],
  ['list_player_sessions', {}, 'GET', `/api/v1/players/${PLAYER_ID}/sessions`, null],
  ['list_player_sessions', { player_id: PLAYER2_ID }, 'GET', `/api/v1/players/${PLAYER2_ID}/sessions`, null],
  ['list_player_matches', { limit: 5 }, 'GET', `/api/v1/players/${PLAYER_ID}/matches?limit=5`, null],
  ['get_player_stats', {}, 'GET', `/api/v1/players/${PLAYER_ID}/stats`, null],
  ['get_player_stats', { player_id: PLAYER2_ID, by_game: true }, 'GET', `/api/v1/players/${PLAYER2_ID}/stats/games`, null],
  ['queue_join', {}, 'POST', '/api/v1/queue', null],
  ['queue_leave', {}, 'DELETE', '/api/v1/queue', null],
  ['queue_status', {}, 'GET', '/api/v1/queue/status', null],
  ['queue_accept', { match_id: 'm1' }, 'POST', '/api/v1/queue/accept', { match_id: 'm1' }],
  ['queue_decline', { match_id: 'm1' }, 'POST', '/api/v1/queue/decline', { match_id: 'm1' }],
  ['list_scenarios', { game_id: 'rootaccess' }, 'GET', '/api/v1/games/rootaccess/scenarios', null],
  ['load_scenario', { session_id: 's1', scenario_id: 'x' }, 'POST', '/api/v1/sessions/s1/debug/load-scenario', { scenario_id: 'x' }],
  ['load_state', { session_id: 's1', state: { data: {} } }, 'POST', '/api/v1/sessions/s1/debug/load-state', { state: { data: {} } }],
]

for (const [tool, args, method, path, body] of REQUESTS) {
  test(`${tool} ${JSON.stringify(args)} sends ${method} ${path}`, async () => {
    const { fetch, calls } = stack(() => json({ ok: true }))
    const client = await connect(apiClient(fetch))

    const result = await client.callTool({ name: tool, arguments: args })

    assert.equal(result.isError, undefined, resultText(result))
    const call = calls.filter(c => !isLogin(c)).at(-1)
    assert.ok(call)
    assert.equal(call.method, method)
    assert.equal(call.path, path)
    assert.equal(call.headers.get('cookie'), `access_token=tok-${PLAYER_ID}; recess_refresh=ref-${PLAYER_ID}`)
    if (body === null) {
      assert.equal(call.body, null)
    } else {
      assert.equal(call.headers.get('content-type'), 'application/json')
      assert.deepEqual(JSON.parse(call.body ?? ''), body)
    }
  })
}

test('create_room and join_room send an Idempotency-Key', async () => {
  const { fetch, calls } = stack()
  let n = 0
  const client = await connect(apiClient(fetch), { newKey: () => `key-${++n}` })

  await client.callTool({ name: 'create_room', arguments: { game_id: 'tictactoe' } })
  await client.callTool({ name: 'join_room', arguments: { code: 'X' } })

  const writes = calls.filter(c => !isLogin(c))
  assert.deepEqual(
    writes.map(c => c.headers.get('idempotency-key')),
    ['key-1', 'key-2'],
  )
})

test('apply_move sends the payload, the phase and a new Idempotency-Key per move', async () => {
  const { fetch, calls } = stack(() => json({ ok: true }))
  let n = 0
  const client = await connect(apiClient(fetch), { newKey: () => `key-${++n}` })

  await client.callTool({ name: 'apply_move', arguments: { session_id: 's1', payload: { card: 'ping' } } })
  await client.callTool({
    name: 'apply_move',
    arguments: { session_id: 's1', payload: { action: 'place', tile: 'relic' }, phase: 0 },
  })

  const [first, second] = calls.filter(c => !isLogin(c))
  assert.equal(first.path, '/api/v1/sessions/s1/move')
  assert.equal(first.method, 'POST')
  assert.deepEqual(JSON.parse(first.body ?? ''), { payload: { card: 'ping' } })
  assert.equal(first.headers.get('idempotency-key'), 'key-1')
  assert.deepEqual(JSON.parse(second.body ?? ''), { payload: { action: 'place', tile: 'relic' }, phase: 0 })
  assert.equal(second.headers.get('idempotency-key'), 'key-2')
})

test('a failed apply_move returns its key, and a retry with it sends the same key', async () => {
  let fail = true
  const { fetch, calls } = stack(() =>
    fail ? json({ error: 'rate limited' }, { status: 429, headers: { 'retry-after': '2' } }) : json({ ok: true }),
  )
  const client = await connect(apiClient(fetch), { newKey: () => 'generated' })

  const failed = await client.callTool({ name: 'apply_move', arguments: { session_id: 's1', payload: { cell: 4 } } })
  assert.equal(failed.isError, true)
  assert.deepEqual(resultJson(failed), {
    status: 429,
    retry_after_secs: 2,
    body: { error: 'rate limited' },
    idempotency_key: 'generated',
  })

  fail = false
  await client.callTool({
    name: 'apply_move',
    arguments: { session_id: 's1', payload: { cell: 4 }, idempotency_key: 'generated' },
  })
  assert.equal(calls.at(-1)?.headers.get('idempotency-key'), 'generated')
})

test('status reports the player and the /auth/me answer', async () => {
  const { fetch, calls } = stack(() => json({ player_id: PLAYER_ID, role: 'player' }))
  const client = await connect(apiClient(fetch))

  const result = await client.callTool({ name: 'status', arguments: {} })

  assert.equal(result.isError, undefined)
  assert.equal(calls.at(-1)?.path, '/auth/me')
  assert.deepEqual(resultJson(result), {
    base_url: 'http://recess.test',
    player_id: PLAYER_ID,
    signed_in: true,
    sign_ins: 1,
    refreshes: 0,
    me: { player_id: PLAYER_ID, role: 'player' },
  })
})

test('status is an error result while the seed is missing', async () => {
  const client = await connect(apiClient(stack().fetch, null))
  const result = await client.callTool({ name: 'status', arguments: {} })
  assert.equal(result.isError, true)
  const body = resultJson(result) as { player_id: unknown; player_error: string; signed_in: boolean }
  assert.equal(body.player_id, null)
  assert.equal(body.signed_in, false)
  assert.match(body.player_error, /make seed-test/)
})

test('login_as switches the player of later calls', async () => {
  const { fetch, calls } = stack(() => json({}))
  const client = await connect(apiClient(fetch))

  const result = await client.callTool({ name: 'login_as', arguments: { player: 'player2_id' } })
  await client.callTool({ name: 'list_player_sessions', arguments: {} })

  assert.equal(result.isError, undefined)
  assert.equal(calls.filter(isLogin).at(-1)?.url.endsWith(PLAYER2_ID), true)
  assert.equal(calls.at(-1)?.path, `/api/v1/players/${PLAYER2_ID}/sessions`)

  const bad = await client.callTool({ name: 'login_as', arguments: { player: 'player99' } })
  assert.equal(bad.isError, true)
})

test('every registered game has a move reference', () => {
  const schema = JSON.parse(readFileSync(join(REPO_ROOT, 'shared/schemas/defs/game_id.json'), 'utf8'))
  assert.deepEqual(Object.keys(GAME_MOVES).sort(), [...schema.enum].sort())
})

for (const gameId of Object.keys(GAME_MOVES)) {
  test(`describe_moves ${gameId} answers payloads, rules and the state schema`, async () => {
    const client = await connect(apiClient(stack().fetch), { repoRoot: REPO_ROOT })

    const result = await client.callTool({
      name: 'describe_moves',
      arguments: { game_id: gameId, include_state_schema: true },
    })

    assert.equal(result.isError, undefined, resultText(result))
    const body = resultJson(result) as {
      payloads: string[]
      rules?: string
      state_schema_path?: string
      state_schema?: { title?: string }
    }
    assert.ok(body.payloads.length > 0)
    const moves = GAME_MOVES[gameId]
    if (moves.doc) {
      assert.ok(body.rules && body.rules.length > 100, `${moves.doc} has a "## 5." Legal actions section`)
      assert.doesNotMatch(body.rules, /^## /m, 'the section stops at the next heading')
    }
    if (moves.stateSchema) {
      assert.ok(existsSync(join(REPO_ROOT, moves.stateSchema)))
      assert.equal(typeof body.state_schema?.title, 'string')
    }
    if (moves.simultaneous) {
      assert.ok(resultText(result).includes('phase.phase_id'))
    }
  })
}
