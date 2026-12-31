import type { AppHotkey, AppHotkeys } from '@tanstack/react-hotkeys'
import { GAME_SHORTCUTS } from '@/games/registry'
import { HAND_HOTKEYS } from '@/ui/cards'
import { type GameScopeUses, GLOBAL_HOTKEYS, HAND_SCOPE, STAGE_SCOPE } from '@/ui/shortcuts'
import { STAGE_HOTKEYS } from '@/ui/stage'

/**
 * Every rebindable action in the app, declared once: global actions, the
 * shared hand and board stage keys, and each game's own. The root
 * `HotkeysProvider` holds it with the player's custom bindings, so the
 * overlay and the settings list actions whose components are not mounted.
 * Ids are stable: saved bindings are keyed by them.
 */
export const APP_HOTKEYS: AppHotkeys = Object.assign(
  {},
  GLOBAL_HOTKEYS,
  HAND_HOTKEYS,
  STAGE_HOTKEYS,
  ...Object.values(GAME_SHORTCUTS).map(g => g?.hotkeys ?? {}),
)

/** Which shared scopes each game uses, for conflict checks. */
export const GAME_SCOPE_USES: GameScopeUses = Object.fromEntries(
  Object.entries(GAME_SHORTCUTS).map(([id, g]) => [
    id,
    { boardStage: g?.boardStage ?? false, hand: g?.hand ?? false },
  ]),
)

/** One titled list of actions in the overlay or the settings. */
export interface ActionGroup {
  /** Scope of the group: `global`, `hand`, `stage` or a game id. */
  scope: string
  /** i18n key of the title, or the game id for a game (its lobby name). */
  title: string
  ids: string[]
}

function idsOf(hotkeys: Readonly<Record<string, AppHotkey>>): string[] {
  return Object.keys(hotkeys)
}

/** Every group, in the order the settings list them. */
export const ACTION_GROUPS: readonly ActionGroup[] = [
  { scope: 'global', title: 'shortcuts.general.title', ids: idsOf(GLOBAL_HOTKEYS) },
  { scope: HAND_SCOPE, title: 'shortcuts.hand.title', ids: idsOf(HAND_HOTKEYS) },
  { scope: STAGE_SCOPE, title: 'shortcuts.stage.title', ids: idsOf(STAGE_HOTKEYS) },
  ...Object.entries(GAME_SHORTCUTS)
    .filter(([, g]) => g && Object.keys(g.hotkeys).length > 0)
    .map(([id, g]) => ({ scope: id, title: id, ids: idsOf(g?.hotkeys ?? {}) })),
]
