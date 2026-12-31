import type { AppHotkeys } from '@tanstack/react-hotkeys'

/**
 * Keys with a translated name. Any other key in a chord is a literal
 * character shown as is (`+`, `0`, `?`).
 */
export const NAMED_KEYS = {
  alt: 'shortcuts.keys.alt',
  arrows: 'shortcuts.keys.arrows',
  cmd: 'shortcuts.keys.cmd',
  ctrl: 'shortcuts.keys.ctrl',
  end: 'shortcuts.keys.end',
  enter: 'shortcuts.keys.enter',
  escape: 'shortcuts.keys.escape',
  home: 'shortcuts.keys.home',
  left: 'shortcuts.keys.left',
  right: 'shortcuts.keys.right',
  shift: 'shortcuts.keys.shift',
  space: 'shortcuts.keys.space',
  wheel: 'shortcuts.keys.wheel',
} as const

export type NamedKey = keyof typeof NAMED_KEYS

/** One key of a chord: a named key or a literal character. */
export type ShortcutKey = NamedKey | '+' | '=' | '-' | '0' | '?'

/** Keys pressed together, in order (`['ctrl', 'wheel']`). */
export type ShortcutChord = readonly ShortcutKey[]

/**
 * A key that cannot be rebound: focus navigation, Escape, the mouse wheel.
 * The overlay lists these next to the rebindable actions.
 */
export interface Shortcut {
  /** Alternatives: any one of these chords does the action. */
  keys: readonly ShortcutChord[]
  /** i18n key of what the shortcut does. */
  action: string
}

/** Scope of the actions every page has. Always active. */
export const GLOBAL_SCOPE = 'global'
/** Scope of the hand card keys, active while a hand is on screen. */
export const HAND_SCOPE = 'hand'
/** Scope of the board stage keys, active while a board stage is on screen. */
export const STAGE_SCOPE = 'stage'

/** What a game declares for its keyboard shortcuts. */
export interface GameShortcuts {
  /** The game draws its board in `BoardStage`, so the board keys apply. */
  boardStage: boolean
  /** The game shows the local hand with the hand keys (1 to 9). */
  hand: boolean
  /**
   * The game's rebindable actions, from `defineAppHotkeys`, each scoped to
   * the game id and named by i18n keys in `meta`. Empty when it has none.
   */
  hotkeys: AppHotkeys
  /** Keys of the game that cannot be rebound, in reading order. */
  fixed: readonly Shortcut[]
}
