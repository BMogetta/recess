/// <reference types="node" />
import { defineConfig, devices } from '@playwright/test'

// Layout fit checks against the dev games preview. Needs no backend: the
// preview renders every game from fixtures, so this starts its own Vite.
// With FIT_PREVIEW=1 it serves the dev-mode build from `npm run build:fit`
// (dist-fit/) with `vite preview` instead of the dev server: CI does this,
// because transforming modules on demand for every worker costs more CPU
// than the checks. /dev/games needs import.meta.env.DEV, which that build
// keeps.
const PORT = Number(process.env.FIT_PORT ?? 3417)
const PREVIEW = process.env.FIT_PREVIEW === '1'
const SERVER = PREVIEW
  ? `npx vite preview --outDir dist-fit --port ${PORT} --strictPort`
  : `npx vite --port ${PORT} --strictPort`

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
    command: SERVER,
    url: `http://localhost:${PORT}/dev/games`,
    reuseExistingServer: !process.env.CI,
    timeout: 60_000,
  },
})
