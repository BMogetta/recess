/**
 * Lobby showcase facts the game list API does not carry.
 *
 * RANKED_GAME_ID mirrors match-service's ranked game (its RANKED_GAME_ID
 * setting, default "tictactoe"): the ranked queue takes no game, so the
 * lobby offers ranked play only on that game.
 */
export const RANKED_GAME_ID = 'tictactoe'

/** Game modes the showcase can badge; labels live in lobby.showcase.modes. */
export type ShowcaseMode = 'base' | 'orders' | 'standard' | 'quick' | 'advanced'

export interface ShowcaseInfo {
  /** Typical length of one game in minutes, low and high (an estimate). */
  minutes?: readonly [number, number]
  /** Room modes worth knowing before creating a room. */
  modes?: readonly ShowcaseMode[]
}

export const GAME_SHOWCASE: Partial<Record<string, ShowcaseInfo>> = {
  tictactoe: { minutes: [1, 3] },
  rootaccess: { minutes: [15, 20] },
  centralyard: { minutes: [20, 30], modes: ['standard', 'quick'] },
  borderwatch: { minutes: [20, 30], modes: ['base', 'orders'] },
  containmentprotocol: { minutes: [25, 35], modes: ['base', 'advanced'] },
  bureaucracy: { minutes: [15, 25] },
  forgedprovenance: { minutes: [15, 30] },
}
