import type { SkinTone as PickerSkinTone } from 'frimousse'
import { EmojiSkinTone } from '@/lib/preferences'

/** Toned variants of one emoji, keyed by tone (Emojibase data via frimousse). */
export type EmojiSkins = Partial<Record<Exclude<EmojiSkinTone, 'default'>, string>>

/** An emoji in its untoned form plus its toned variants, when it has any. */
export interface EmojiWithSkins {
  emoji: string
  skins?: EmojiSkins
}

/**
 * The tone choices, each with a raised hand as its swatch. U+270B takes a
 * modifier, so every swatch renders natively without loading emoji data.
 */
export const SKIN_TONE_OPTIONS: readonly { tone: EmojiSkinTone; swatch: string }[] = [
  { tone: EmojiSkinTone.Default, swatch: '✋' },
  { tone: EmojiSkinTone.Light, swatch: '✋\u{1F3FB}' },
  { tone: EmojiSkinTone.MediumLight, swatch: '✋\u{1F3FC}' },
  { tone: EmojiSkinTone.Medium, swatch: '✋\u{1F3FD}' },
  { tone: EmojiSkinTone.MediumDark, swatch: '✋\u{1F3FE}' },
  { tone: EmojiSkinTone.Dark, swatch: '✋\u{1F3FF}' },
]

export const SKIN_TONE_LABEL_KEYS: Record<EmojiSkinTone, string> = {
  default: 'emoji.tone.default',
  light: 'emoji.tone.light',
  'medium-light': 'emoji.tone.mediumLight',
  medium: 'emoji.tone.medium',
  'medium-dark': 'emoji.tone.mediumDark',
  dark: 'emoji.tone.dark',
}

/** Our setting value in frimousse's vocabulary ("none" for no modifier). */
export function toPickerSkinTone(tone: EmojiSkinTone | undefined): PickerSkinTone {
  return !tone || tone === EmojiSkinTone.Default ? 'none' : tone
}

/**
 * The emoji to insert for the sender's tone. Only an emoji that has toned
 * variants changes; any other emoji (a face, a flag, an object) is returned
 * untouched, and "default" always gives the untoned form.
 */
export function applySkinTone(e: EmojiWithSkins, tone: EmojiSkinTone | undefined): string {
  if (!tone || tone === EmojiSkinTone.Default) return e.emoji
  return e.skins?.[tone] ?? e.emoji
}
