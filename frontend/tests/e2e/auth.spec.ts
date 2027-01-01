import type { Browser, BrowserContext } from '@playwright/test'
import { expect, test } from './fixtures'

const SESSION_COOKIE = 'recess_session'
const REFRESH_COOKIE = 'recess_refresh'

/**
 * Opens a browser signed in through a session of its own. Logging out
 * revokes the session family of the browser that logs out, so a test must
 * never log out with the pool's saved state: that state would be dead for
 * every later test of the run.
 */
async function freshSession(browser: Browser, playerId: string): Promise<BrowserContext> {
  const ctx = await browser.newContext()
  const res = await ctx.request.get(`/auth/test-login?player_id=${playerId}`)
  expect(res.status()).toBe(204)
  return ctx
}

async function cookie(ctx: BrowserContext, name: string) {
  return (await ctx.cookies()).find(c => c.name === name)
}

function base64url(value: string): string {
  return Buffer.from(value).toString('base64url')
}

/**
 * Rewrites an access token so the server answers it with token_expired.
 * The claims stay the same, with exp in the past, under a kid no
 * verification key matches. The server cannot be asked for an already
 * expired token and its clock cannot be moved, and the auth middleware
 * answers a token signed with a retired key exactly like an expired one
 * (401 token_expired), so the browser takes the same silent refresh path.
 */
function expiredToken(token: string): string {
  const [, payload, signature] = token.split('.')
  const claims = JSON.parse(Buffer.from(payload, 'base64url').toString())
  const now = Math.floor(Date.now() / 1000)
  claims.iat = now - 20 * 60
  claims.exp = now - 60
  const header = { alg: 'EdDSA', typ: 'JWT', kid: 'retired-test-key' }
  return [base64url(JSON.stringify(header)), base64url(JSON.stringify(claims)), signature].join('.')
}

test.describe('Auth and access control', () => {
  test('error boundary catches render errors and shows recovery UI', async ({ singlePlayer }) => {
    const { p1 } = singlePlayer

    await p1.goto('/test/error')

    await expect(p1.getByText('SOMETHING WENT WRONG')).toBeVisible({ timeout: 10_000 })
    await expect(p1.getByText('Test error triggered intentionally')).toBeVisible()

    await expect(p1.getByRole('button', { name: 'Try Again' })).toBeVisible()
    await expect(p1.getByRole('button', { name: 'Back to Lobby' })).toBeVisible()
  })

  test('logout from the user menu ends the session', async ({ browser, singlePlayer }) => {
    const ctx = await freshSession(browser, singlePlayer.p1Id)
    try {
      const page = await ctx.newPage()
      await page.goto('/')
      await expect(page.getByTestId('game-option-tictactoe')).toBeVisible({ timeout: 10_000 })

      const before = await ctx.cookies()
      expect(before.find(c => c.name === SESSION_COOKIE)).toBeTruthy()
      expect(before.find(c => c.name === REFRESH_COOKIE)).toBeTruthy()

      await page.getByTestId('user-menu-trigger').click()
      await page.getByTestId('logout-menu-item').click()
      await expect(page).toHaveURL(/\/login$/, { timeout: 10_000 })

      // Both cookies are cleared.
      expect(await cookie(ctx, SESSION_COOKIE)).toBeUndefined()
      expect(await cookie(ctx, REFRESH_COOKIE)).toBeUndefined()
      expect((await ctx.request.get('/auth/me')).status()).toBe(401)

      // The session is revoked on the server too: the old cookies, put back,
      // no longer authenticate a call or refresh.
      await ctx.addCookies(
        before.filter(c => c.name === SESSION_COOKIE || c.name === REFRESH_COOKIE),
      )
      const me = await ctx.request.get('/auth/me')
      expect(me.status()).toBe(401)
      const api = await ctx.request.get(`/api/v1/players/${singlePlayer.p1Id}/sessions`)
      expect(api.status()).toBe(401)
      const refresh = await ctx.request.post('/auth/refresh')
      expect(refresh.status()).toBe(401)
    } finally {
      await ctx.close()
    }
  })

  test('an expired access token is refreshed silently', async ({ browser, singlePlayer }) => {
    const ctx = await freshSession(browser, singlePlayer.p1Id)
    try {
      const access = await cookie(ctx, SESSION_COOKIE)
      const refreshBefore = await cookie(ctx, REFRESH_COOKIE)
      expect(access).toBeTruthy()
      expect(refreshBefore).toBeTruthy()

      const expired = expiredToken(access!.value)
      await ctx.addCookies([{ ...access!, value: expired }])
      const stale = await ctx.request.get('/auth/me')
      expect(stale.status()).toBe(401)
      expect((await stale.json()).error).toBe('token_expired')

      const page = await ctx.newPage()
      const refreshed = page.waitForResponse(
        r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/auth/refresh',
      )
      await page.goto('/')
      expect((await refreshed).status()).toBe(204)

      // The app stays signed in and never visits the login page.
      await expect(page.getByTestId('game-option-tictactoe')).toBeVisible({ timeout: 10_000 })
      expect(new URL(page.url()).pathname).not.toBe('/login')

      // Both tokens were rotated, and the new access token works.
      const accessAfter = await cookie(ctx, SESSION_COOKIE)
      const refreshAfter = await cookie(ctx, REFRESH_COOKIE)
      expect(accessAfter?.value).toBeTruthy()
      expect(accessAfter?.value).not.toBe(expired)
      expect(refreshAfter?.value).toBeTruthy()
      expect(refreshAfter?.value).not.toBe(refreshBefore!.value)
      const me = await ctx.request.get('/auth/me')
      expect(me.status()).toBe(200)
      expect((await me.json()).id).toBe(singlePlayer.p1Id)
    } finally {
      await ctx.close()
    }
  })
})
