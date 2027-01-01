import type { TFunction } from 'i18next'

/** The fields bot naming reads from a room player. */
interface NamedPlayer {
  id: string
  username: string
  is_bot?: boolean
  bot_profile?: string
  seat?: number
}

const KNOWN_PROFILES = new Set(['easy', 'medium', 'hard', 'aggressive'])

/**
 * Numbers the bots in a room 1, 2, ... by seat (list order breaks ties and
 * covers players without a seat), so each bot gets a stable, readable name.
 */
export function botNumbers(players: readonly NamedPlayer[]): Map<string, number> {
  const bots = players
    .map((p, i) => ({ p, i }))
    .filter(({ p }) => p.is_bot)
    .sort((a, b) => (a.p.seat ?? a.i) - (b.p.seat ?? b.i) || a.i - b.i)
  return new Map(bots.map(({ p }, n) => [p.id, n + 1]))
}

/**
 * Display name for a bot in the current language, e.g. "Bot Hard #2". The
 * technical username (bot:hard:ab12cd34) stays the bot's identity; only
 * what the UI shows changes.
 */
export function botDisplayName(t: TFunction, profile: string | undefined, n: number): string {
  if (profile && KNOWN_PROFILES.has(profile)) {
    return t('bots.displayName', { profile: t(`bots.profile.${profile}`), n })
  }
  return t('bots.displayNameNoProfile', { n })
}

/**
 * Returns players with every bot's username replaced by its display name.
 * Humans are returned unchanged, and so is the array when it has no bots.
 */
export function withBotDisplayNames<P extends NamedPlayer>(
  players: readonly P[],
  t: TFunction,
): P[] {
  const numbers = botNumbers(players)
  if (numbers.size === 0) return players as P[]
  return players.map(p => {
    const n = numbers.get(p.id)
    return n === undefined ? p : { ...p, username: botDisplayName(t, p.bot_profile, n) }
  })
}

/**
 * Label of a bot profile in the current language: the translated name for
 * the built-in profiles, the capitalized profile id for any other.
 */
export function botProfileName(t: TFunction, name: string): string {
  return KNOWN_PROFILES.has(name)
    ? t(`bots.profile.${name}`)
    : name.charAt(0).toUpperCase() + name.slice(1)
}
