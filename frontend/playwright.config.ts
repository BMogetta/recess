/// <reference types="node" />
import { defineConfig, devices } from '@playwright/test'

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
    { name: 'setup', testMatch: /.*\.setup\.ts/ },
    {
      name: 'tests',
      use: { ...devices['Desktop Chrome'] },
      dependencies: ['setup'],
      testMatch: /\.spec\.ts$/,
    },
  ],
})
