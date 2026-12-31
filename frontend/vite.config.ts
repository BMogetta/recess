import { devtools } from '@tanstack/devtools-vite'
import { tanstackRouter } from '@tanstack/router-plugin/vite'
import react from '@vitejs/plugin-react'
import { execFileSync } from 'child_process'
import { resolve } from 'path'
import { defineConfig } from 'vitest/config'
import { emojibase } from './vite-plugins/emojibase.ts'
import { runtimeConfig } from './vite-plugins/runtimeConfig.ts'

function git(args: string[]): string | null {
  try {
    const out = execFileSync('git', args, { stdio: ['ignore', 'pipe', 'ignore'] })
      .toString()
      .trim()
    return out || null
  } catch {
    return null
  }
}

// An explicit VITE_APP_VERSION wins: release.yml passes the release tag and
// the Makefile passes a git-derived version (the Docker build context and the
// dev container have no .git). Without one, derive it from git: the dev
// server shows `dev-<sha>`, a build shows the nearest frontend tag plus
// commits ahead and sha. "unknown" only when git is unavailable too.
function resolveAppVersion(command: 'serve' | 'build'): string {
  const fromEnv = process.env.VITE_APP_VERSION?.trim()
  if (fromEnv && fromEnv !== 'unknown') return fromEnv
  if (command === 'serve') {
    const sha = git(['rev-parse', '--short', 'HEAD'])
    return sha ? `dev-${sha}` : 'dev'
  }
  const described = git([
    'describe',
    '--tags',
    '--match',
    'frontend-v*',
    '--long',
    '--dirty',
    '--always',
  ])
  return described ? described.replace(/^frontend-/, '') : 'unknown'
}

export default defineConfig(({ command }) => ({
  define: {
    'import.meta.env.VITE_APP_VERSION': JSON.stringify(resolveAppVersion(command)),
  },
  plugins: [
    devtools(),
    // Please make sure that '@tanstack/router-plugin' is passed before '@vitejs/plugin-react'
    tanstackRouter({
      target: 'react',
      autoCodeSplitting: true,
    }),
    react(),
    emojibase(),
    runtimeConfig(),
  ],
  resolve: {
    alias: {
      '@': resolve(__dirname, 'src'),
    },
  },
  server: {
    port: 3000,
    proxy: {
      '/api': 'http://localhost:8080',
      '/auth': 'http://localhost:8080',
      '/ws': {
        target: 'ws://localhost:8080',
        ws: true,
      },
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}'],
    exclude: ['tests/e2e/**', 'node_modules/**'],
    coverage: {
      provider: 'v8',
      reporter: ['text', 'json-summary'],
      reportsDirectory: './coverage',
    },
  },
}))
