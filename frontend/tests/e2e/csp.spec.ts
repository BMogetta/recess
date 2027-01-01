import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'
import { setupAndStartGame } from './helpers'

/**
 * The stack serves the app through Traefik with the production
 * Content-Security-Policy (infra/traefik/config/security.yml). These tests
 * load the main pages and fail on any securitypolicyviolation event, so a
 * change that needs an inline script, eval or a new origin shows up here
 * instead of as a broken page in production.
 */

type Violation = { directive: string; blockedURI: string; sourceFile: string; sample: string }

declare global {
  interface Window {
    __cspViolations?: Violation[]
  }
}

/** Records every CSP violation of the page's documents from the first script on. */
async function watchCsp(page: Page) {
  await page.addInitScript(() => {
    window.__cspViolations = []
    document.addEventListener('securitypolicyviolation', e => {
      window.__cspViolations?.push({
        directive: e.effectiveDirective,
        blockedURI: e.blockedURI,
        sourceFile: e.sourceFile,
        sample: e.sample,
      })
    })
  })
}

async function expectNoViolations(page: Page) {
  await page.waitForLoadState('networkidle').catch(() => {})
  const violations = await page.evaluate(() => window.__cspViolations ?? [])
  expect(violations).toEqual([])
}

test.describe('Content-Security-Policy', () => {
  test('login page', async ({ browser }) => {
    const ctx = await browser.newContext()
    const page = await ctx.newPage()
    await watchCsp(page)
    const res = await page.goto('/login')
    expect(res?.headers()['content-security-policy']).toContain("script-src 'self';")
    await expect(page.getByRole('button').or(page.getByRole('link')).first()).toBeVisible()
    await expectNoViolations(page)
    await ctx.close()
  })

  test('lobby and a game', async ({ players }) => {
    const { p1, p2, p1Id } = players
    await watchCsp(p1)
    await p1.goto('/')
    await expect(p1.getByTestId('create-room-btn')).toBeVisible({ timeout: 10_000 })
    await expectNoViolations(p1)

    await setupAndStartGame(p1, p2, p1Id)
    await expectNoViolations(p1)
  })
})
