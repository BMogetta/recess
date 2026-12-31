// Minimal cookie-backed HTTP client for the recess HTTP API, authenticated via
// the TEST_MODE-only /auth/test-login endpoint.

export type ToolResult = {
  content: Array<{ type: 'text'; text: string }>
  isError?: boolean
}

export type ApiClient = {
  login(playerId: string): Promise<void>
  callApi(path: string, init?: RequestInit): Promise<ToolResult>
}

export type ApiClientOptions = {
  baseUrl: string
  // Injected so tests can assert the requests without a running stack.
  fetch?: typeof fetch
}

export function createApiClient({ baseUrl, fetch: fetchImpl = fetch }: ApiClientOptions): ApiClient {
  let cookieHeader = ''

  function captureSetCookie(res: Response): void {
    // Collect every Set-Cookie; store just the name=value pairs for replay.
    const pairs = res.headers
      .getSetCookie()
      .map(c => c.split(';')[0].trim())
      .filter(Boolean)
    if (pairs.length === 0) return
    const existing = new Map<string, string>()
    for (const p of [...cookieHeader.split(';').map(s => s.trim()), ...pairs]) {
      const i = p.indexOf('=')
      if (i > 0) existing.set(p.slice(0, i), p.slice(i + 1))
    }
    cookieHeader = Array.from(existing, ([k, v]) => `${k}=${v}`).join('; ')
  }

  async function request(path: string, init: RequestInit = {}): Promise<{ status: number; body: unknown }> {
    const headers = new Headers(init.headers)
    if (cookieHeader) headers.set('cookie', cookieHeader)
    if (init.body && !headers.has('content-type')) {
      headers.set('content-type', 'application/json')
    }
    const res = await fetchImpl(`${baseUrl}${path}`, { ...init, headers })
    captureSetCookie(res)
    const text = await res.text()
    const contentType = res.headers.get('content-type') ?? ''
    const body: unknown = contentType.includes('application/json') && text ? JSON.parse(text) : text
    return { status: res.status, body }
  }

  async function login(playerId: string): Promise<void> {
    const res = await request(`/auth/test-login?player_id=${encodeURIComponent(playerId)}`)
    if (res.status !== 200 && res.status !== 204) {
      throw new Error(
        `test-login failed (${res.status}): ${typeof res.body === 'string' ? res.body : JSON.stringify(res.body)}. ` +
          'Ensure auth-service is running with TEST_MODE=true and RECESS_PLAYER_ID (or the seed fallback) is a seeded test player UUID.',
      )
    }
  }

  // Failures become a structured tool result instead of throwing: MCP
  // clients surface tool errors awkwardly.
  async function callApi(path: string, init: RequestInit = {}): Promise<ToolResult> {
    try {
      const res = await request(path, init)
      if (res.status >= 400) {
        return { ...asTextResult({ status: res.status, body: res.body }), isError: true }
      }
      return asTextResult(res.body)
    } catch (e) {
      return { ...asTextResult({ error: e instanceof Error ? e.message : String(e) }), isError: true }
    }
  }

  return { login, callApi }
}

function asTextResult(data: unknown): ToolResult {
  return {
    content: [{ type: 'text', text: typeof data === 'string' ? data : JSON.stringify(data, null, 2) }],
  }
}
