/**
 * Access Tokens needed to win by player count, as the engine sets them. The
 * game state carries the live value (`tokens_to_win`); this table is for the
 * rules panel, the lobby preview and states that predate the field.
 * @package
 */
export const TOKENS_TO_WIN: readonly (readonly [players: number, tokens: number])[] = [
  [2, 7],
  [3, 5],
  [4, 4],
  [5, 3],
]

/** @package */
export function tokensToWinFor(playerCount: number): number {
  const row = TOKENS_TO_WIN.find(([players]) => players === playerCount)
  return row ? row[1] : TOKENS_TO_WIN[TOKENS_TO_WIN.length - 1][1]
}
