// Option lists of the dev page preview. The /dev/preview route validates
// its search params with them, and route validation stays in the eager route
// tree, so this module imports no components, fixtures or styles: importing
// the preview itself from there would put the whole preview in the entry
// bundle.

import type { PreviewLang, PreviewTheme } from '../games-preview/options'

export const PREVIEW_PAGES = [
  'lobby',
  'room',
  'profile',
  'friends',
  'dms',
  'notifications',
  'settings',
  'login',
  'admin',
] as const
export type PreviewPage = (typeof PREVIEW_PAGES)[number]

/** Room states the dev preview can show, picked with the preview's Room control. */
export const ROOM_SCENARIOS = [
  'host',
  'guest',
  'private',
  'alone',
  'full',
  'five',
  'spectator',
  'solo',
] as const
export type RoomScenario = (typeof ROOM_SCENARIOS)[number]

/** Lobby states the dev preview can show, picked with the preview's Lobby control. */
export const LOBBY_SCENARIOS = ['default', 'solo'] as const
export type LobbyScenario = (typeof LOBBY_SCENARIOS)[number]

export interface PagePreviewSelection {
  page: PreviewPage
  theme: PreviewTheme
  /** Which room state the Room page shows. */
  room?: RoomScenario
  /** Which game list the Lobby page shows. */
  lobby?: LobbyScenario
  lang?: PreviewLang
}
