/// <reference types="node" />
import { defineConfig, devices } from '@playwright/test'

// The feature flag specs (flags-*.spec.ts) flip Unleash flags, which are
// global to the stack: maintenance mode blocks every write and chat off
// breaks the chat specs. So they never run beside other specs, and only when
// E2E_FLAG_SPECS=1 (CI, make test, make test-flags). Then they are the
// teardown of `setup`, which Playwright starts only after every project that
// depends on `setup` has finished, and their project runs one test at a time.
// A teardown always runs in full, whatever the run selects, which is why it
// is opt-in: a run of one file or one grep (make test-one) leaves it out.
const FLAG_SPECS = /flags-.*\.spec\.ts$/
const runFlagSpecs = process.env.E2E_FLAG_SPECS === '1'

export default defineConfig({
  testDir: './tests/e2e',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  // CI runs two shards, each on a 4 vCPU runner that also hosts the whole
  // stack; three workers leave headroom for it. Tests share one stack per
  // shard, so isolation comes from the player pool (see fixtures.ts).
  workers: process.env.CI ? 3 : 4,
  // CI logs need a console reporter; each shard writes a blob report that the
  // workflow merges into one HTML report.
  reporter: process.env.CI ? [['list'], ['blob']] : 'html',
  timeout: 30_000,

  use: {
    baseURL: 'http://localhost',
    trace: 'on-first-retry',
    screenshot: 'only-on-failure',
  },

  projects: [
    { name: 'setup', testMatch: /.*\.setup\.ts/, teardown: runFlagSpecs ? 'flags' : undefined },
    {
      name: 'tests',
      use: { ...devices['Desktop Chrome'] },
      dependencies: ['setup'],
      testMatch: /\.spec\.ts$/,
      testIgnore: FLAG_SPECS,
    },
    {
      name: 'flags',
      use: { ...devices['Desktop Chrome'] },
      testMatch: FLAG_SPECS,
      // Without E2E_FLAG_SPECS=1 the project has no tests, so no run picks
      // a flag spec up by accident.
      testIgnore: runFlagSpecs ? undefined : FLAG_SPECS,
      workers: 1,
      // Each flag flip takes up to a minute to reach the services and the
      // browser (SDK polling), and every spec flips a flag and back.
      timeout: 240_000,
    },
  ],
})
