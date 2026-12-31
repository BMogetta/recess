import assert from 'node:assert/strict'
import { test } from 'node:test'
import { Client } from '@modelcontextprotocol/sdk/client/index.js'
import { InMemoryTransport } from '@modelcontextprotocol/sdk/inMemory.js'
import { createApiClient } from './client.js'
import { createServer } from './server.js'

const BASE_URL = 'http://recess.test'
const PLAYER_ID = '11111111-1111-4111-8111-111111111111'

type Call = { url: string; method: string; headers: Headers; body: string | null }

// Records every request and answers from `respond`, so tools run without a stack.
function mockFetch(respond: (call: Call) => Response): { fetch: typeof fetch; calls: Call[] } {
  const calls: Call[] = []
  const fetchMock = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const call: Call = {
      url: String(input),
      method: init?.method ?? 'GET',
      headers: new Headers(init?.headers),
      body: typeof init?.body === 'string' ? init.body : null,
    }
    calls.push(call)
    return respond(call)
  }
  return { fetch: fetchMock, calls }
}

function json(body: unknown, init: ResponseInit = {}): Response {
  return new Response(JSON.stringify(body), {
    ...init,
    headers: { 'content-type': 'application/json', ...init.headers },
  })
}

async function connect(fetchImpl: typeof fetch): Promise<Client> {
  const api = createApiClient({ baseUrl: BASE_URL, fetch: fetchImpl })
  await api.login(PLAYER_ID)
  const [clientTransport, serverTransport] = InMemoryTransport.createLinkedPair()
  await createServer(api, PLAYER_ID).connect(serverTransport)
  const client = new Client({ name: 'test', version: '0.0.0' })
  await client.connect(clientTransport)
  return client
}

test('lists every tool', async () => {
  const { fetch } = mockFetch(() => new Response(null, { status: 204 }))
  const client = await connect(fetch)
  const { tools } = await client.listTools()
  assert.deepEqual(tools.map(t => t.name).sort(), [
    'apply_move',
    'get_session',
    'list_games',
    'list_player_sessions',
    'list_scenarios',
    'load_scenario',
    'load_state',
    'surrender',
  ])
})

test('get_session sends an authenticated GET for the encoded session id', async () => {
  const session = { id: 'abc', phase: 'playing' }
  const { fetch, calls } = mockFetch(call =>
    call.url.includes('/auth/test-login')
      ? new Response(null, { status: 204, headers: { 'set-cookie': 'access_token=tok; Path=/; HttpOnly' } })
      : json(session),
  )
  const client = await connect(fetch)

  const result = await client.callTool({ name: 'get_session', arguments: { session_id: 'a/b c' } })

  assert.equal(calls[0].url, `${BASE_URL}/auth/test-login?player_id=${PLAYER_ID}`)
  const call = calls[1]
  assert.equal(call.url, `${BASE_URL}/api/v1/sessions/a%2Fb%20c`)
  assert.equal(call.method, 'GET')
  assert.equal(call.headers.get('cookie'), 'access_token=tok')
  assert.equal(call.headers.get('content-type'), null)
  assert.equal(call.body, null)
  assert.equal(result.isError, undefined)
  assert.deepEqual(result.content, [{ type: 'text', text: JSON.stringify(session, null, 2) }])
})

test('list_player_sessions defaults to the authenticated player', async () => {
  const { fetch, calls } = mockFetch(call =>
    call.url.includes('/auth/test-login') ? new Response(null, { status: 204 }) : json([]),
  )
  const client = await connect(fetch)

  await client.callTool({ name: 'list_player_sessions', arguments: {} })

  assert.equal(calls[1].url, `${BASE_URL}/api/v1/players/${PLAYER_ID}/sessions`)
})

test('apply_move sends an authenticated JSON POST with the payload', async () => {
  const { fetch, calls } = mockFetch(call =>
    call.url.includes('/auth/test-login')
      ? new Response(null, { status: 204, headers: { 'set-cookie': 'access_token=tok; Path=/' } })
      : json({ ok: true }),
  )
  const client = await connect(fetch)

  await client.callTool({ name: 'apply_move', arguments: { session_id: 's1', payload: { card: 'ping' } } })
  await client.callTool({ name: 'surrender', arguments: { session_id: 's1' } })

  const [move, surrender] = calls.slice(1)
  assert.equal(move.url, `${BASE_URL}/api/v1/sessions/s1/move`)
  assert.equal(move.method, 'POST')
  assert.equal(move.headers.get('content-type'), 'application/json')
  assert.equal(move.headers.get('cookie'), 'access_token=tok')
  assert.deepEqual(JSON.parse(move.body ?? ''), { payload: { card: 'ping' } })
  assert.equal(surrender.url, `${BASE_URL}/api/v1/sessions/s1/surrender`)
  assert.equal(surrender.method, 'POST')
  assert.deepEqual(JSON.parse(surrender.body ?? ''), {})
})

test('cookies merge across responses and later values win', async () => {
  const { fetch, calls } = mockFetch(call => {
    if (call.url.includes('/auth/test-login')) {
      const headers = new Headers()
      headers.append('set-cookie', 'access_token=old; Path=/')
      headers.append('set-cookie', 'refresh=a=b; Path=/; HttpOnly')
      return new Response(null, { status: 204, headers })
    }
    return json([], { headers: { 'set-cookie': 'access_token=new; Path=/' } })
  })
  const client = await connect(fetch)

  await client.callTool({ name: 'list_games', arguments: {} })
  await client.callTool({ name: 'list_games', arguments: {} })

  assert.equal(calls[1].headers.get('cookie'), 'access_token=old; refresh=a=b')
  assert.equal(calls[2].headers.get('cookie'), 'access_token=new; refresh=a=b')
})

test('an HTTP error becomes an error tool result with status and body', async () => {
  const { fetch } = mockFetch(call =>
    call.url.includes('/auth/test-login') ? new Response(null, { status: 204 }) : json({ error: 'not found' }, { status: 404 }),
  )
  const client = await connect(fetch)

  const result = await client.callTool({ name: 'get_session', arguments: { session_id: 'missing' } })

  assert.equal(result.isError, true)
  assert.deepEqual(result.content, [
    { type: 'text', text: JSON.stringify({ status: 404, body: { error: 'not found' } }, null, 2) },
  ])
})

test('login fails loudly when test-login is rejected', async () => {
  const { fetch } = mockFetch(() => new Response('test mode off', { status: 404 }))
  const api = createApiClient({ baseUrl: BASE_URL, fetch })
  await assert.rejects(api.login(PLAYER_ID), /test-login failed \(404\): test mode off/)
})
