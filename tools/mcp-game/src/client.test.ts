import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createApiClient } from './client.js'
import { createPlayerResolver } from './player.js'
import {
  apiClient,
  BASE_URL,
  isLogin,
  json,
  loginResponse,
  mockFetch,
  PLAYER_ID,
  PLAYER2_ID,
  resultJson,
  stack,
} from './test-helpers.js'

test('nothing is requested until the first call, which signs in first', async () => {
  const { fetch, calls } = stack(() => json([]))
  const api = apiClient(fetch)
  assert.equal(calls.length, 0)

  await api.callApi('/api/v1/games')

  assert.equal(calls[0].url, `${BASE_URL}/auth/test-login?player_id=${PLAYER_ID}`)
  assert.equal(calls[1].path, '/api/v1/games')
  assert.equal(calls[1].headers.get('cookie'), `access_token=tok-${PLAYER_ID}; recess_refresh=ref-${PLAYER_ID}`)

  await api.callApi('/api/v1/games')
  assert.equal(calls.filter(isLogin).length, 1, 'signs in once')
})

test('a stack that is down is a tool error, and the next call recovers', async () => {
  let up = false
  const { fetch, calls } = mockFetch(call => {
    if (!up) throw new TypeError('fetch failed', { cause: Object.assign(new Error('refused'), { code: 'ECONNREFUSED' }) })
    return isLogin(call) ? loginResponse(call) : json({ ok: true })
  })
  const api = apiClient(fetch)

  const down = await api.callApi('/api/v1/games')
  assert.equal(down.isError, true)
  assert.match((resultJson(down) as { error: string }).error, /Cannot reach http:\/\/recess\.test \(ECONNREFUSED\).*make up-test/)

  up = true
  const res = await api.callApi('/api/v1/games')
  assert.equal(res.isError, undefined)
  assert.equal(calls.filter(isLogin).length, 2)
})

test('a missing seed file is a tool error that says how to fix it', async () => {
  const { fetch, calls } = stack()
  const res = await apiClient(fetch, null).callApi('/api/v1/games')
  assert.equal(res.isError, true)
  assert.match((resultJson(res) as { error: string }).error, /make seed-test/)
  assert.equal(calls.length, 0)
})

test('a rejected test-login is a tool error with the status and body', async () => {
  const { fetch } = mockFetch(() => new Response('test mode off', { status: 404 }))
  const res = await apiClient(fetch).callApi('/api/v1/games')
  assert.equal(res.isError, true)
  assert.match((resultJson(res) as { error: string }).error, /test-login as .* failed \(404\): test mode off/)
})

test('a 401 refreshes the session and retries the request once', async () => {
  let expired = true
  const { fetch, calls } = stack(call => {
    if (call.path === '/auth/refresh') {
      expired = false
      const headers = new Headers()
      headers.append('set-cookie', 'access_token=fresh; Path=/; HttpOnly')
      headers.append('set-cookie', 'recess_refresh=ref-2; Path=/auth/refresh; HttpOnly')
      return new Response(null, { status: 204, headers })
    }
    return expired ? json({ error: 'token_expired' }, { status: 401 }) : json({ ok: true })
  })
  const api = apiClient(fetch)

  const res = await api.callApi('/api/v1/games')

  assert.equal(res.isError, undefined)
  assert.deepEqual(
    calls.map(c => `${c.method} ${c.path.split('?')[0]}`),
    ['GET /auth/test-login', 'GET /api/v1/games', 'POST /auth/refresh', 'GET /api/v1/games'],
  )
  assert.equal(calls[2].headers.get('cookie'), `access_token=tok-${PLAYER_ID}; recess_refresh=ref-${PLAYER_ID}`)
  assert.equal(calls[3].headers.get('cookie'), 'access_token=fresh; recess_refresh=ref-2')
  assert.equal(api.state().refreshes, 1)
})

test('a refused refresh signs in again and retries', async () => {
  let logins = 0
  const { fetch, calls } = mockFetch(call => {
    if (isLogin(call)) {
      logins++
      return loginResponse(call)
    }
    if (call.path === '/auth/refresh') {
      // auth-service clears the cookies when the family is gone.
      const headers = new Headers({ 'content-type': 'application/json' })
      headers.append('set-cookie', 'access_token=; Path=/; Max-Age=0')
      headers.append('set-cookie', 'recess_refresh=; Path=/auth/refresh; Max-Age=0')
      return new Response(JSON.stringify({ error: 'session expired or revoked' }), { status: 401, headers })
    }
    return logins < 2 ? json({ error: 'session_revoked' }, { status: 401 }) : json({ ok: true })
  })
  const api = apiClient(fetch)

  const res = await api.callApi('/api/v1/games')

  assert.equal(res.isError, undefined)
  assert.equal(logins, 2)
  assert.equal(calls.at(-1)?.headers.get('cookie'), `access_token=tok-${PLAYER_ID}; recess_refresh=ref-${PLAYER_ID}`)
})

test('concurrent 401s share one refresh', async () => {
  let expired = false
  let refreshes = 0
  const { fetch } = stack(async call => {
    if (call.path === '/auth/refresh') {
      refreshes++
      await new Promise(r => setTimeout(r, 10))
      expired = false
      return new Response(null, { status: 204, headers: { 'set-cookie': 'access_token=fresh; Path=/' } })
    }
    return expired ? json({ error: 'token_expired' }, { status: 401 }) : json({ ok: true })
  })
  const api = apiClient(fetch)
  await api.callApi('/api/v1/games')
  expired = true

  const results = await Promise.all([api.callApi('/a'), api.callApi('/b'), api.callApi('/c')])

  assert.deepEqual(
    results.map(r => r.isError),
    [undefined, undefined, undefined],
  )
  // Two refreshes with one refresh token would read as token reuse.
  assert.equal(refreshes, 1)
})

test('a persistent 401 is returned after one retry', async () => {
  const { fetch, calls } = stack(call =>
    call.path === '/auth/refresh' ? new Response(null, { status: 204 }) : json({ error: 'forbidden' }, { status: 401 }),
  )
  const res = await apiClient(fetch).callApi('/api/v1/games')
  assert.equal(res.isError, true)
  assert.deepEqual(resultJson(res), { status: 401, body: { error: 'forbidden' } })
  assert.equal(calls.filter(c => c.path === '/api/v1/games').length, 2)
})

test('Retry-After is surfaced in the error', async () => {
  const { fetch } = stack(() => json({ error: 'rate limited' }, { status: 429, headers: { 'retry-after': '7' } }))
  const res = await apiClient(fetch).callApi('/api/v1/sessions/s/move', { method: 'POST', body: '{}' })
  assert.deepEqual(resultJson(res), { status: 429, retry_after_secs: 7, body: { error: 'rate limited' } })
})

test('loginAs switches the player by seed key and later calls use its cookies', async () => {
  const { fetch, calls } = stack(() => json({}))
  const api = apiClient(fetch)
  await api.callApi('/api/v1/games')

  assert.equal(await api.loginAs('player2'), PLAYER2_ID)
  await api.callApi('/api/v1/games')

  assert.equal(api.currentPlayer(), PLAYER2_ID)
  assert.equal(calls.at(-1)?.headers.get('cookie'), `access_token=tok-${PLAYER2_ID}; recess_refresh=ref-${PLAYER2_ID}`)
  assert.equal(api.state().signed_in, true)
  await assert.rejects(api.loginAs('nobody'), /no player "nobody"/)
})

test('a new seed applies without a restart', async () => {
  let seed = JSON.stringify({ player1_id: PLAYER_ID })
  const { fetch, calls } = stack(() => json({}))
  const api = createApiClient({
    baseUrl: BASE_URL,
    fetch,
    players: createPlayerResolver({ env: {}, seedPaths: ['/seed'], readFile: () => seed }),
  })
  await api.callApi('/api/v1/games')

  seed = JSON.stringify({ player1_id: PLAYER2_ID })
  await api.callApi('/api/v1/games')

  assert.equal(calls.filter(isLogin).at(-1)?.url.endsWith(PLAYER2_ID), true)
  assert.equal(calls.at(-1)?.headers.get('cookie'), `access_token=tok-${PLAYER2_ID}; recess_refresh=ref-${PLAYER2_ID}`)
})

test('a 401 is not retried as another player after a concurrent login_as', async () => {
  let release: () => void = () => undefined
  const gate = new Promise<void>(r => {
    release = r
  })
  const { fetch, calls } = stack(async call => {
    if (call.path === '/api/v1/sessions/s1/surrender') {
      await gate
      return json({ error: 'token_expired' }, { status: 401 })
    }
    return json({})
  })
  const api = apiClient(fetch)
  await api.callApi('/api/v1/games')

  const pending = api.callApi('/api/v1/sessions/s1/surrender', { method: 'POST', body: '{}' })
  await new Promise(r => setTimeout(r, 0))
  await api.loginAs(PLAYER2_ID)
  release()
  const res = await pending

  assert.equal(res.isError, true)
  assert.match((resultJson(res) as { error: string }).error, /player changed/)
  assert.equal(calls.filter(c => c.path.endsWith('/surrender')).length, 1)
})

test('a failed login_as does not fail calls that were waiting on it', async () => {
  const { fetch } = mockFetch(async call => {
    if (isLogin(call)) {
      await new Promise(r => setTimeout(r, 10))
      return call.url.endsWith(PLAYER2_ID) ? new Response('player not found', { status: 404 }) : loginResponse(call)
    }
    return json({ ok: true })
  })
  const api = apiClient(fetch)
  await api.callApi('/api/v1/games')

  const switching = assert.rejects(api.loginAs(PLAYER2_ID), /failed \(404\)/)
  const res = await api.callApi('/api/v1/games')

  await switching
  assert.equal(res.isError, undefined, JSON.stringify(res))
})
