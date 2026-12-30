/// <reference types="node" />
import { defineConfig, devices } from '@playwright/test'

// Layout fit checks against the dev games preview. Needs no backend: the
// preview renders every game from fixtures, so this starts its own Vite.
const PORT = Number(process.env.FIT_PORT ?? 3417)

export default defineConfig({
  testDir: './tests/fit',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  workers: process.env.CI ? 2 : 4,
  reporter: process.env.CI ? 'list' : 'line',
  timeout: 30_000,
  use: {
    ...devices['Desktop Chrome'],
    baseURL: `http://localhost:${PORT}`,
  },
  webServer: {
    command: `npx vite --port ${PORT} --strictPort`,
    url: `http://localhost:${PORT}/dev/games`,
    reuseExistingServer: !process.env.CI,
    timeout: 60_000,
  },
})
