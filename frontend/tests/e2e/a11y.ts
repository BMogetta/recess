/**
 * Accessibility assertions for e2e specs, backed by axe-core.
 *
 * Only serious and critical WCAG 2.1 A/AA violations fail a check. Violations
 * that already existed when the check was introduced are recorded in
 * `a11y-baseline.json` (page -> rule id + normalized selector) so CI fails
 * only on new ones. Fixing a baselined violation leaves a stale entry, which
 * is reported as a test annotation; remove it from the baseline in the same
 * change.
 *
 * Selectors are normalized so the baseline survives data and style changes:
 * UUIDs, CSS-module hashes, `:nth-child()` indexes and digits inside attribute
 * values or ids are collapsed, and attribute selectors are sorted. The cost is that a new violation on a sibling of a
 * baselined element (another row of the same list) is not reported.
 *
 * Regenerate the baseline only after fixing violations, never to hide new
 * ones. Run it against a freshly seeded stack, with the whole suite, so the
 * pages are in the same state as in CI:
 *
 *   A11Y_UPDATE_BASELINE=replace npx playwright test   # rewrite scanned pages
 *   A11Y_UPDATE_BASELINE=merge npx playwright test     # add to existing entries
 */

import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import AxeBuilder from '@axe-core/playwright'
import { expect, type Page, type TestInfo } from '@playwright/test'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const BASELINE_FILE = path.join(__dirname, 'a11y-baseline.json')

const WCAG_TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
const FAILING_IMPACTS = new Set(['serious', 'critical'])

export interface A11yEntry {
  rule: string
  target: string
}

type Baseline = Record<string, A11yEntry[]>

const UUID_RE = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/gi
// Vite CSS-module class names look like `._panel_1x9ab_12`: the hash changes
// whenever the stylesheet changes, so keep only the local class name.
const CSS_MODULE_RE = /\._([A-Za-z][\w-]*?)_[a-z0-9]{5}_\d+/g
const NTH_CHILD_RE = /:nth-child\(\d+\)/g
const ATTR_VALUE_RE = /="([^"]*)"/g
// Generated ids (React useId and similar) change with render order.
const ID_RE = /#([^\s>.:[#]+)/g
// axe lists attribute selectors in no fixed order (`[a][b]` vs `[b][a]`).
const ATTR_RUN_RE = /(?:\[[^\]]+\])+/g

/** Makes an axe selector stable across runs (see the file header). */
export function normalizeTarget(target: string): string {
  return target
    .replace(UUID_RE, '<uuid>')
    .replace(CSS_MODULE_RE, '.$1')
    .replace(NTH_CHILD_RE, ':nth-child(n)')
    .replace(ATTR_VALUE_RE, (_, value: string) => `="${value.replace(/\d+/g, '#')}"`)
    .replace(ID_RE, (_, id: string) => `#${id.replace(/\d+/g, 'N')}`)
    .replace(ATTR_RUN_RE, run => (run.match(/\[[^\]]+\]/g) ?? []).sort().join(''))
}

function readBaseline(): Baseline {
  try {
    return JSON.parse(fs.readFileSync(BASELINE_FILE, 'utf-8'))
  } catch {
    return {}
  }
}

function key(e: A11yEntry): string {
  return `${e.rule} ${e.target}`
}

function sortEntries(entries: A11yEntry[]): A11yEntry[] {
  const unique = new Map(entries.map(e => [key(e), e]))
  return [...unique.values()].sort((a, b) => key(a).localeCompare(key(b)))
}

function withLock(fn: () => void): void {
  // Parallel workers update the same file for different pages.
  const lock = `${BASELINE_FILE}.lock`
  const deadline = Date.now() + 10_000
  for (;;) {
    try {
      fs.writeFileSync(lock, String(process.pid), { flag: 'wx' })
      break
    } catch {
      // A lock left by a crashed worker is stale after a few seconds.
      try {
        if (Date.now() - fs.statSync(lock).mtimeMs > 30_000) fs.unlinkSync(lock)
      } catch {
        // Released in the meantime.
      }
      if (Date.now() > deadline) throw new Error(`could not lock ${lock}`)
      Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 50)
    }
  }
  try {
    fn()
  } finally {
    fs.unlinkSync(lock)
  }
}

function updateBaseline(pageName: string, found: A11yEntry[], mode: string): void {
  withLock(() => {
    const baseline = readBaseline()
    const entries = sortEntries(
      mode === 'merge' ? [...(baseline[pageName] ?? []), ...found] : found,
    )
    if (entries.length > 0) baseline[pageName] = entries
    else delete baseline[pageName]
    const sorted = Object.fromEntries(
      Object.entries(baseline).sort(([a], [b]) => a.localeCompare(b)),
    )
    fs.writeFileSync(BASELINE_FILE, `${JSON.stringify(sorted, null, 2)}\n`)
  })
}

/**
 * Runs axe on the current page state and returns serious/critical
 * violations. `include` limits the scan to one element (a dialog or panel).
 */
export async function scanPage(page: Page, include?: string): Promise<A11yEntry[]> {
  let builder = new AxeBuilder({ page }).withTags(WCAG_TAGS)
  if (include) builder = builder.include(include)
  const results = await builder.analyze()
  const entries: A11yEntry[] = []
  for (const v of results.violations) {
    if (!v.impact || !FAILING_IMPACTS.has(v.impact)) continue
    for (const node of v.nodes) {
      entries.push({ rule: v.id, target: normalizeTarget(node.target.join(' >>> ')) })
    }
  }
  return sortEntries(entries)
}

/**
 * Fails the test when the page has serious/critical violations that are not
 * in the baseline for `pageName`.
 */
export async function expectNoNewA11yViolations(
  page: Page,
  pageName: string,
  testInfo: TestInfo,
  options: { include?: string } = {},
): Promise<void> {
  const found = await scanPage(page, options.include)

  const mode = process.env.A11Y_UPDATE_BASELINE
  if (mode) {
    updateBaseline(pageName, found, mode)
    return
  }

  const allowed = new Set((readBaseline()[pageName] ?? []).map(key))
  const foundKeys = new Set(found.map(key))
  const fresh = found.filter(e => !allowed.has(key(e)))
  const stale = [...allowed].filter(k => !foundKeys.has(k))

  if (stale.length > 0) {
    testInfo.annotations.push({
      type: 'a11y-baseline-not-seen',
      description: `${pageName}: not found in this run (fixed, or not rendered): ${stale.join('; ')}`,
    })
  }

  expect(
    fresh,
    `New serious/critical a11y violations on "${pageName}". Fix them (rule docs: https://dequeuniversity.com/rules/axe/); do not add them to a11y-baseline.json.`,
  ).toEqual([])
}
