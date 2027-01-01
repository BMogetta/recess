/**
 * Helpers for the feature flag specs (flags-*.spec.ts). They flip flags
 * through the Unleash admin API of the test stack, so they must only run in
 * the `flags` project (see playwright.config.ts): a flag is global state that
 * every other spec would see.
 */
import fs from 'node:fs'
import http from 'node:http'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect, type Page, test } from '@playwright/test'

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..')

/** Unleash environment the services and the frontend evaluate flags in. */
const UNLEASH_ENV = 'development'

// Traefik routes Unleash by host name on the same port as the app. The
// request goes to the loopback address with that Host header, so it does
// not depend on the runner resolving *.localhost names.
const UNLEASH_HOST = process.env.UNLEASH_HOST ?? 'unleash.localhost'
const TRAEFIK_ADDR = process.env.E2E_TRAEFIK_ADDR ?? '127.0.0.1'
const TRAEFIK_PORT = Number(process.env.E2E_TRAEFIK_PORT ?? 80)

/**
 * The admin token the compose stack seeds into Unleash
 * (INIT_ADMIN_API_TOKENS), read from the compose file so the value lives in
 * one place. UNLEASH_ADMIN_TOKEN overrides it.
 */
function adminToken(): string | undefined {
  if (process.env.UNLEASH_ADMIN_TOKEN) return process.env.UNLEASH_ADMIN_TOKEN
  const compose = fs.readFileSync(path.join(REPO_ROOT, 'docker-compose.services.yml'), 'utf-8')
  return compose.match(/INIT_ADMIN_API_TOKENS:\s*"([^"]+)"/)?.[1]
}
const ADMIN_TOKEN = adminToken()

/**
 * How long a flip may take to show: the Go SDK and the browser SDK both poll
 * every 15 s, and Unleash caches what it serves them.
 */
export const FLAG_PROPAGATION_MS = 60_000

function unleashRequest(
  method: 'GET' | 'POST',
  urlPath: string,
): Promise<{ status: number; body: string }> {
  return new Promise((resolve, reject) => {
    const headers: http.OutgoingHttpHeaders = { host: UNLEASH_HOST, accept: 'application/json' }
    if (ADMIN_TOKEN) headers.authorization = ADMIN_TOKEN
    const req = http.request(
      { host: TRAEFIK_ADDR, port: TRAEFIK_PORT, method, path: urlPath, headers },
      res => {
        let body = ''
        res.setEncoding('utf8')
        res.on('data', chunk => {
          body += chunk
        })
        res.on('end', () => resolve({ status: res.statusCode ?? 0, body }))
      },
    )
    req.on('error', reject)
    req.end()
  })
}

/** The state infra/unleash/seed.sh gives the flag in the test stack. */
function seededState(flag: string): boolean {
  const file = path.join(REPO_ROOT, 'infra/unleash/environments.json')
  const entries: { feature: string; environment: string; enabled: boolean }[] = JSON.parse(
    fs.readFileSync(file, 'utf-8'),
  )
  const entry = entries.find(e => e.feature === flag && e.environment === UNLEASH_ENV)
  if (!entry) throw new Error(`${flag} has no seeded ${UNLEASH_ENV} state`)
  return entry.enabled
}

/** Turns the flag on or off. Unleash keeps the seeded default strategy. */
export async function setFlag(flag: string, enabled: boolean): Promise<void> {
  const action = enabled ? 'on' : 'off'
  const res = await unleashRequest(
    'POST',
    `/api/admin/projects/default/features/${encodeURIComponent(flag)}/environments/${UNLEASH_ENV}/${action}`,
  )
  if (res.status < 200 || res.status >= 300) {
    throw new Error(`Unleash ${action} ${flag} answered ${res.status}: ${res.body}`)
  }
}

/**
 * Puts the flag in its seeded state. Specs call it first, so a flag left
 * flipped by an interrupted run does not leak into the next one.
 */
export async function resetFlag(flag: string): Promise<void> {
  await setFlag(flag, seededState(flag))
}

/**
 * Sets the flag for the duration of `body`, then puts back its seeded state,
 * also when `body` throws. The caller waits for the seeded state to reach the
 * stack before relying on it.
 */
export async function withFlag(flag: string, enabled: boolean, body: () => Promise<void>) {
  await setFlag(flag, enabled)
  try {
    await body()
  } finally {
    await resetFlag(flag)
  }
}

/**
 * Polls `probe` until it returns `expected`, for as long as a flip may take to
 * land. Specs check the seeded state this way before flipping too: a retry
 * starts right after a failed attempt reset the flag, while the services and
 * the browser may still hold the flipped value.
 */
export async function expectEventually<T>(probe: () => Promise<T>, expected: T) {
  await expect.poll(probe, { timeout: FLAG_PROPAGATION_MS, intervals: [1000] }).toEqual(expected)
}

/**
 * Reloads the page until `assertion` passes. A fresh page load fetches the
 * flags at once instead of waiting for the next 15 s poll.
 */
export async function expectAfterReload(page: Page, assertion: () => Promise<void>) {
  await expect(async () => {
    await page.reload()
    await assertion()
  }).toPass({ timeout: FLAG_PROPAGATION_MS, intervals: [2000, 5000] })
}

/**
 * A sharded run with E2E_FLAG_SPECS=1 runs the `flags` teardown project in
 * full in every shard, so the flag specs skip every shard but the first
 * instead of running twice. CI runs them in a job of their own, unsharded.
 */
export function skipOutsideFirstShard() {
  const shard = test.info().config.shard
  test.skip(shard !== null && shard.current !== 1, 'flag specs run in the first shard only')
}
