// Fakes shared by the tests: a recording fetch, a seed file and an MCP
// client wired to the server in memory. No stack is needed.

import { Client } from '@modelcontextprotocol/sdk/client/index.js'
import { InMemoryTransport } from '@modelcontextprotocol/sdk/inMemory.js'
import { type ApiClient, createApiClient } from './client.js'
import { createPlayerResolver } from './player.js'
import { createServer, type ServerOptions } from './server.js'

export const BASE_URL = 'http://recess.test'
export const PLAYER_ID = '11111111-1111-4111-8111-111111111111'
export const PLAYER2_ID = '22222222-2222-4222-8222-222222222222'
export const SEED = JSON.stringify({ player1_id: PLAYER_ID, player2_id: PLAYER2_ID, player1_username: 'p1' })

export type Call = { url: string; path: string; method: string; headers: Headers; body: string | null }

// Records every request and answers from `respond`.
export function mockFetch(respond: (call: Call) => Response | Promise<Response>): {
  fetch: typeof fetch
  calls: Call[]
} {
  const calls: Call[] = []
  const fetchMock = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const url = String(input)
    const call: Call = {
      url,
      path: url.slice(BASE_URL.length),
      method: init?.method ?? 'GET',
      headers: new Headers(init?.headers),
      body: typeof init?.body === 'string' ? init.body : null,
    }
    calls.push(call)
    return respond(call)
  }
  return { fetch: fetchMock, calls }
}

export function json(body: unknown, init: ResponseInit = {}): Response {
  return new Response(JSON.stringify(body), {
    ...init,
    headers: { 'content-type': 'application/json', ...init.headers },
  })
}

// A test-login answer that sets an access and a refresh cookie for the player.
export function loginResponse(call: Call): Response {
  const player = new URL(call.url).searchParams.get('player_id')
  const headers = new Headers()
  headers.append('set-cookie', `access_token=tok-${player}; Path=/; HttpOnly`)
  headers.append('set-cookie', `recess_refresh=ref-${player}; Path=/auth/refresh; HttpOnly`)
  return new Response(null, { status: 204, headers })
}

export function isLogin(call: Call): boolean {
  return call.path.startsWith('/auth/test-login')
}

// Answers test-login, and everything else with `respond`.
export function stack(respond: (call: Call) => Response | Promise<Response> = () => json({})) {
  return mockFetch(call => (isLogin(call) ? loginResponse(call) : respond(call)))
}

export function apiClient(fetchImpl: typeof fetch, seed: string | null = SEED): ApiClient {
  return createApiClient({
    baseUrl: BASE_URL,
    fetch: fetchImpl,
    players: createPlayerResolver({
      env: {},
      seedPaths: ['/seed/.players.json'],
      readFile: () => {
        if (seed === null) throw new Error('ENOENT')
        return seed
      },
    }),
  })
}

export async function connect(api: ApiClient, opts: ServerOptions = {}): Promise<Client> {
  const [clientTransport, serverTransport] = InMemoryTransport.createLinkedPair()
  await createServer(api, opts).connect(serverTransport)
  const client = new Client({ name: 'test', version: '0.0.0' })
  await client.connect(clientTransport)
  return client
}

// The text of a tool result (the SDK types callTool's answer loosely).
export function resultText(result: unknown): string {
  const content = (result as { content: Array<{ type: string; text: string }> }).content
  return content[0].text
}

export function resultJson(result: unknown): unknown {
  return JSON.parse(resultText(result))
}
