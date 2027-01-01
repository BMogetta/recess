import { MotionGlobalConfig } from 'motion/react'
import type { PlayerSettingMap } from './schema-generated.zod'
import { applySkin, type SkinId } from './skins'

// Value sets of the appearance and privacy preferences. They mirror the enums
// in shared/schemas/defs/player_setting_map.json, which the backend enforces.

export const FontFamily = {
  House: 'house',
  Atkinson: 'atkinson',
  OpenDyslexic: 'opendyslexic',
  Serif: 'serif',
} as const
export type FontFamily = (typeof FontFamily)[keyof typeof FontFamily]

/** Curated accents. Each one is tuned per theme in styles/preferences.css. */
export const Accent = {
  Default: 'default',
  Rose: 'rose',
  Teal: 'teal',
  Azure: 'azure',
  Violet: 'violet',
} as const
export type Accent = (typeof Accent)[keyof typeof Accent]

export const Density = {
  Comfortable: 'comfortable',
  Compact: 'compact',
} as const
export type Density = (typeof Density)[keyof typeof Density]

export const ColorVision = {
  Default: 'default',
  Protanopia: 'protanopia',
  Deuteranopia: 'deuteranopia',
  Tritanopia: 'tritanopia',
} as const
export type ColorVision = (typeof ColorVision)[keyof typeof ColorVision]

export const AnimationSpeed = {
  Normal: 'normal',
  Fast: 'fast',
  None: 'none',
} as const
export type AnimationSpeed = (typeof AnimationSpeed)[keyof typeof AnimationSpeed]

/** Size of the cards in the player's own hand, in every card game. */
export const HandCardSize = {
  Small: 'small',
  Medium: 'medium',
  Large: 'large',
} as const
export type HandCardSize = (typeof HandCardSize)[keyof typeof HandCardSize]

/**
 * Surface of the game table: the game's own material (a Borderwatch map) or
 * the theme's plain felt. High contrast always shows plain felt.
 */
export const TableStyle = {
  Material: 'material',
  Felt: 'felt',
} as const
export type TableStyle = (typeof TableStyle)[keyof typeof TableStyle]

/**
 * Mouse cursor set. System keeps the operating system's cursors; the others
 * are the bundled sets under public/cursors/ (credits in docs/credits.md).
 * High contrast always shows the system cursors.
 */
export const CursorStyle = {
  System: 'system',
  Clean: 'clean',
  Ink: 'ink',
  Tabletop: 'tabletop',
} as const
export type CursorStyle = (typeof CursorStyle)[keyof typeof CursorStyle]

/**
 * How the game table is drawn: seen from straight above (flat) or leaning
 * away in perspective (tilted). The own hand stays upright either way.
 */
export const TablePerspective = {
  Flat: 'flat',
  Tilted: 'tilted',
} as const
export type TablePerspective = (typeof TablePerspective)[keyof typeof TablePerspective]

/** Where the friends entry lives: the floating button or an app header item. */
export const FriendsEntry = {
  Floating: 'floating',
  Header: 'header',
} as const
export type FriendsEntry = (typeof FriendsEntry)[keyof typeof FriendsEntry]
/**
 * Skin tone the sender applies to emoji that support a modifier. The other
 * five values are the Fitzpatrick tones, named like frimousse's skin tones.
 */
export const EmojiSkinTone = {
  Default: 'default',
  Light: 'light',
  MediumLight: 'medium-light',
  Medium: 'medium',
  MediumDark: 'medium-dark',
  Dark: 'dark',
} as const
export type EmojiSkinTone = (typeof EmojiSkinTone)[keyof typeof EmojiSkinTone]

/** Sound set of the global UI sounds (lib/sfx/uiSounds.ts). */
export const UiSoundProfile = {
  Classic: 'classic',
  Tabletop: 'tabletop',
  Minimal: 'minimal',
  Retro: 'retro',
  Off: 'off',
} as const
export type UiSoundProfile = (typeof UiSoundProfile)[keyof typeof UiSoundProfile]

/**
 * Stored profile values that were renamed, with their current value. A
 * settings copy cached in the browser before the rename still holds them;
 * user-service rewrites its own stored copies.
 */
const RENAMED_UI_SOUND_PROFILES: Readonly<Record<string, UiSoundProfile>> = {
  quiet: UiSoundProfile.Minimal,
}

/** The current name of a stored profile value; other values pass through. */
export function normalizeUiSoundProfile(profile: string | undefined): string | undefined {
  return (profile !== undefined && RENAMED_UI_SOUND_PROFILES[profile]) || profile
}

export const AllowGameInvites = {
  Anyone: 'anyone',
  FriendsOnly: 'friends_only',
} as const
export type AllowGameInvites = (typeof AllowGameInvites)[keyof typeof AllowGameInvites]

/** Duration multiplier per effective motion mode (--motion-scale in CSS). */
export const MOTION_SCALE: Record<AnimationSpeed, number> = {
  normal: 1,
  fast: 0.5,
  none: 0,
}

/**
 * Effective motion mode. Reduce motion and animation speed "none" both turn
 * motion off; "fast" halves durations.
 */
export function motionMode(s: PlayerSettingMap): AnimationSpeed {
  if (s.reduce_motion || s.animation_speed === AnimationSpeed.None) return AnimationSpeed.None
  return s.animation_speed === AnimationSpeed.Fast ? AnimationSpeed.Fast : AnimationSpeed.Normal
}

function setAttr(el: HTMLElement, name: string, value: string | null) {
  if (value === null) el.removeAttribute(name)
  else el.setAttribute(name, value)
}

/**
 * Mirrors the visual preferences onto <html> attributes; styles/
 * preferences.css maps each attribute to design tokens. Defaults remove the
 * attribute, so a player who never touched a preference gets the plain theme.
 */
export function applyPreferences(s: PlayerSettingMap): void {
  const el = document.documentElement
  if (s.theme) applySkin(s.theme as SkinId)
  setAttr(
    el,
    'data-font',
    s.font_family && s.font_family !== FontFamily.House ? s.font_family : null,
  )
  // Layouts that keep clear of the floating Friends button read this.
  setAttr(el, 'data-friends-entry', s.friends_entry === FriendsEntry.Header ? 'header' : null)
  setAttr(el, 'data-font-size', s.font_size && s.font_size !== 'medium' ? s.font_size : null)
  setAttr(el, 'data-accent', s.accent && s.accent !== Accent.Default ? s.accent : null)
  setAttr(el, 'data-density', s.density === Density.Compact ? Density.Compact : null)
  setAttr(
    el,
    'data-hand-size',
    s.hand_card_size === HandCardSize.Small || s.hand_card_size === HandCardSize.Large
      ? s.hand_card_size
      : null,
  )
  setAttr(el, 'data-table-style', s.table_style === TableStyle.Felt ? TableStyle.Felt : null)
  setAttr(
    el,
    'data-table-tilt',
    s.table_perspective === TablePerspective.Tilted ? TablePerspective.Tilted : null,
  )
  setAttr(
    el,
    'data-cursor',
    s.cursor_style && s.cursor_style !== CursorStyle.System ? s.cursor_style : null,
  )
  setAttr(el, 'data-contrast', s.high_contrast ? 'high' : null)
  setAttr(
    el,
    'data-cvd',
    s.color_vision && s.color_vision !== ColorVision.Default ? s.color_vision : null,
  )
  const motion = motionMode(s)
  setAttr(el, 'data-motion', motion === AnimationSpeed.Normal ? null : motion)
  // Motion (the animation library) has no duration multiplier, but it can
  // finish every animation instantly; "fast" is applied per transition by
  // scaleTransition in hooks/useMotionPreference.
  MotionGlobalConfig.skipAnimations = motion === AnimationSpeed.None
}
