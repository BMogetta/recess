/**
 * Unleash client config for the frontend.
 *
 * The browser reads flags from the Unleash frontend API (read-only) through
 * the same-origin path `/flags`: the edge proxy (Traefik in compose and in the
 * cluster) rewrites it to Unleash's `/api/frontend`. A path instead of a host
 * baked in at build time keeps one image valid in every environment and needs
 * no CORS or extra CSP entry.
 *
 * The client key is a frontend-scoped Unleash token. It is not secret (it can
 * only read evaluated flags of one environment), but it differs per
 * environment, so it is not baked into the bundle either: the frontend
 * container writes it into `/config.js` at startup from the
 * `UNLEASH_FRONTEND_TOKEN` env var, and `index.html` loads that script before
 * the app. Without a token the client never starts and every flag stays at the
 * default its component uses before flags are ready.
 */

import type { IConfig } from '@unleash/proxy-client-react'

/** Same-origin path the edge proxy maps to Unleash's `/api/frontend`. */
export const FLAGS_PATH = '/flags'

/** Shape of `window.__RECESS_CONFIG__`, set by `/config.js` at runtime. */
export interface RuntimeConfig {
  unleashFrontendToken?: unknown
}

declare global {
  interface Window {
    __RECESS_CONFIG__?: RuntimeConfig
  }
}

export interface ResolvedFlagsConfig {
  config: IConfig
  /** False when no token is configured: the client is built but never fetches. */
  startClient: boolean
}

// The Unleash client refuses an empty key even when it never starts.
const UNUSED_CLIENT_KEY = 'flags-disabled'

/**
 * Builds the Unleash client config from the runtime config and the page
 * origin. Pure so it can be unit tested; `flagsConfig` below applies it to the
 * real window.
 */
export function resolveFlagsConfig(
  runtime: RuntimeConfig | undefined,
  origin: string,
): ResolvedFlagsConfig {
  const raw = runtime?.unleashFrontendToken
  const token = typeof raw === 'string' ? raw.trim() : ''
  return {
    config: {
      // The client needs an absolute URL; the path keeps it on this origin.
      url: new URL(FLAGS_PATH, origin).toString(),
      clientKey: token || UNUSED_CLIENT_KEY,
      appName: 'frontend',
      // The Unleash environment comes from the token, not from the client.
      refreshInterval: 15,
      disableMetrics: false,
    },
    startClient: token !== '',
  }
}

export const flagsConfig = resolveFlagsConfig(window.__RECESS_CONFIG__, window.location.origin)

/**
 * Canonical flag names. Importing these keeps typos from silently disabling
 * gates (a missing flag defaults to its fallback, not an error).
 */
export const Flags = {
  MaintenanceMode: 'maintenance-mode',
  RankedMatchmakingEnabled: 'ranked-matchmaking-enabled',
  ChatEnabled: 'chat-enabled',
  ChatGifsEnabled: 'chat-gifs-enabled',
  AchievementsEnabled: 'achievements-enabled',
  GameTicTacToeEnabled: 'game-tictactoe-enabled',
  GameRootAccessEnabled: 'game-rootaccess-enabled',
  GameCentralYardEnabled: 'game-centralyard-enabled',
  GameBorderwatchEnabled: 'game-borderwatch-enabled',
  GameContainmentProtocolEnabled: 'game-containmentprotocol-enabled',
  GameBureaucracyEnabled: 'game-bureaucracy-enabled',
  GameForgedProvenanceEnabled: 'game-forgedprovenance-enabled',
  DevtoolsForAdmins: 'devtools-for-admins',
  GameInvitesEnabled: 'game-invites-enabled',
} as const
