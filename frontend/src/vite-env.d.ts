/// <reference types="vite/client" />
/// <reference types="@testing-library/jest-dom" />

interface ImportMetaEnv {
  /** True when running on Vite dev server or in Vitest. */
  readonly DEV: boolean
  /** True when running in production mode. */
  readonly PROD: boolean
  /** "development" | "production" */
  readonly MODE: string
  /** Set to "true" in Docker test builds for Playwright (enables testIds). */
  readonly VITE_TEST_MODE?: string
  /** Build version injected by vite.config.ts (release tag, git describe, or dev-<sha>). */
  readonly VITE_APP_VERSION: string
  /** Same-origin base URL of the Emojibase data, injected by vite-plugins/emojibase.ts. */
  readonly VITE_EMOJIBASE_URL: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}

declare module '*.module.css' {
  const classes: Record<string, string>
  export default classes
}
