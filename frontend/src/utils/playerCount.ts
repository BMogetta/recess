import type { TFunction } from 'i18next'

/**
 * Localized player count for a game: "2 players" when the game takes a fixed
 * number of players, "2–5 players" for a range. Reversed or missing bounds
 * collapse to the single value that is known.
 */
export function formatPlayerCount(t: TFunction, min: number, max: number): string {
  const lo = Math.min(min, max)
  const hi = Math.max(min, max)
  if (lo === hi) return t('lobby.playerCount', { count: lo })
  return t('lobby.playerRange', { min: lo, max: hi })
}

/**
 * Player count a game is offered for in the lobby. A game with solo play also
 * takes one player in a solo room, so its count starts at 1; min_players stays
 * the minimum for a table.
 */
export function formatGamePlayerCount(
  t: TFunction,
  game: { min_players: number; max_players: number; solo?: boolean },
): string {
  return formatPlayerCount(t, game.solo ? 1 : game.min_players, game.max_players)
}
