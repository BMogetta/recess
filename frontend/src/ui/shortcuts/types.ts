/**
 * Keys with a translated name. Any other key in a chord is a literal
 * character shown as is (`+`, `0`, `?`).
 */
export const NAMED_KEYS = {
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

export interface Shortcut {
  /** Alternatives: any one of these chords does the action. */
  keys: readonly ShortcutChord[]
  /** i18n key of what the shortcut does. */
  action: string
}

/** What a game declares for the keyboard shortcuts overlay. */
export interface GameShortcuts {
  /** The game draws its board in `BoardStage`, so the board keys apply. */
  boardStage: boolean
  /** The game's own keys, in reading order. Empty when it has none. */
  shortcuts: readonly Shortcut[]
}
