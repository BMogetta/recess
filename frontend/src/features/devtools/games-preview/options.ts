// Option lists of the dev games preview. The /dev/games route validates its
// search params with them, and route validation stays in the eager route
// tree, so this module imports no components, fixtures or styles: importing
// the preview itself from there would put the whole preview in the entry
// bundle.

export const PREVIEW_GAMES = [
  'rootaccess',
  'tictactoe',
  'centralyard',
  'borderwatch',
  'containmentprotocol',
  'bureaucracy',
  'forgedprovenance',
] as const
export type PreviewGame = (typeof PREVIEW_GAMES)[number]

export const PREVIEW_SCENARIOS = [
  'start',
  'mid',
  'myTurn',
  'opponentTurn',
  'gameOver',
  'spectator',
  'sellBonus',
  'roundEnd',
  'stalled',
  'fullHand',
  'claimable',
  'ordersTargeting',
  'drawPhase',
  'scoutReturn',
  'postStates',
  'finalRound',
  'victory',
  'defeat',
] as const
export type PreviewScenario = (typeof PREVIEW_SCENARIOS)[number]

export const PREVIEW_THEMES = ['dark', 'light', 'slate', 'ivory'] as const
export type PreviewTheme = (typeof PREVIEW_THEMES)[number]

export const PREVIEW_VIEWS = [
  'kit',
  'dice',
  'sheet',
  'gallery',
  'replay',
  'solo',
  ...PREVIEW_GAMES,
] as const
export type PreviewView = (typeof PREVIEW_VIEWS)[number]

export const PREVIEW_FRAMES = ['preview', 'app'] as const
/**
 * 'preview' shows the preview toolbars; 'app' hides them behind a stand-in
 * of the real app header, so a game gets exactly the space it has in a real
 * session (used by the fit checks).
 */
export type PreviewFrame = (typeof PREVIEW_FRAMES)[number]

export const PREVIEW_LANGS = ['en', 'es'] as const
export type PreviewLang = (typeof PREVIEW_LANGS)[number]

export interface GamesPreviewSelection {
  game: PreviewView
  scenario: PreviewScenario
  theme: PreviewTheme
  frame?: PreviewFrame
  lang?: PreviewLang
}
