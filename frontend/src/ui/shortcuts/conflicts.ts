import {
  type AppHotkey,
  type AppHotkeyBinding,
  type HotkeyPlatform,
  matchesKeyboardEvent,
  normalizeHotkey,
  resolveHotkeys,
} from '@tanstack/react-hotkeys'
import { GLOBAL_SCOPE, HAND_SCOPE, STAGE_SCOPE } from './types'

/** Which shared scopes a game uses, from its `GameShortcuts`. */
export interface ScopeUse {
  boardStage: boolean
  hand: boolean
}

export type GameScopeUses = Readonly<Partial<Record<string, ScopeUse>>>

function isShared(scope: string): boolean {
  return scope === HAND_SCOPE || scope === STAGE_SCOPE
}

function uses(game: ScopeUse | undefined, shared: string): boolean {
  if (!game) return false
  return shared === HAND_SCOPE ? game.hand : game.boardStage
}

/**
 * Whether actions in two scopes can be active at the same time, so one key
 * cannot serve both. Global overlaps everything. The shared hand and stage
 * scopes overlap the games that show a hand or a stage (and each other when
 * a game shows both). Two different games never overlap, so `P` can pass in
 * one game and mean something else in another.
 *
 * TanStack's own check only knows "same scope or global", which would let
 * a game reuse a hand key; this adds the shared scopes.
 */
export function scopesOverlap(a: string, b: string, games: GameScopeUses): boolean {
  if (a === b || a === GLOBAL_SCOPE || b === GLOBAL_SCOPE) return true
  if (isShared(a) && isShared(b)) {
    return Object.values(games).some(g => uses(g, a) && uses(g, b))
  }
  if (isShared(a)) return uses(games[b], a)
  if (isShared(b)) return uses(games[a], b)
  return false
}

/** Every chord a binding fires on for the platform, normalized for comparison. */
export function bindingChords(binding: AppHotkeyBinding, platform: HotkeyPlatform): string[] {
  if (binding == null) return []
  const chords = resolveHotkeys(binding, platform) as unknown as readonly (string | string[])[]
  return chords.map(c =>
    // Sequences are compared step by step joined; this app records chords only.
    Array.isArray(c)
      ? c.map(step => normalizeHotkey(step, platform)).join(' ')
      : normalizeHotkey(c, platform),
  )
}

/**
 * Other actions that would share a key with `id` if it used `binding`.
 * `appHotkeys` are the effective ones (custom bindings applied). With the
 * recorded key press, a chord written differently that the same press
 * fires (numpad 1 and `1`) counts too.
 */
export function findBindingConflicts(
  id: string,
  binding: AppHotkeyBinding,
  appHotkeys: Readonly<Record<string, AppHotkey>>,
  games: GameScopeUses,
  platform: HotkeyPlatform,
  pressed?: KeyboardEvent,
): AppHotkey[] {
  const self = appHotkeys[id]
  if (!self) return []
  const wanted = new Set(bindingChords(binding, platform))
  if (wanted.size === 0) return []
  const scope = self.scope ?? GLOBAL_SCOPE
  return Object.values(appHotkeys).filter(
    other =>
      other.id !== id &&
      scopesOverlap(scope, other.scope ?? GLOBAL_SCOPE, games) &&
      bindingChords(other.hotkey, platform).some(
        c => wanted.has(c) || (pressed !== undefined && firesOn(pressed, c, platform)),
      ),
  )
}

function firesOn(event: KeyboardEvent, chord: string, platform: HotkeyPlatform): boolean {
  // A sequence (joined with spaces) never matches a single press.
  if (chord.includes(' ')) return false
  try {
    return matchesKeyboardEvent(event, chord as never, platform)
  } catch {
    return false
  }
}
