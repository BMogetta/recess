/** Longest text message either chat input (room chat, direct messages) takes. */
export const CHAT_MESSAGE_MAX = 500

// Characters that render as nothing but survive String.prototype.trim:
// format characters (zero width space and joiners, word joiner, bidi marks),
// variation selectors, the Hangul fillers, the Braille blank and the
// Mongolian vowel separator.
const INVISIBLE = /[\s\p{Cf}\p{Variation_Selector}\u115F\u1160\u180E\u2800\u3164\uFFA0]/gu

/**
 * The draft as it should be sent: trimmed, or empty when it shows nothing,
 * so a message of spaces or invisible characters never becomes a blank
 * bubble. Emoji sequences keep their joiners because they also carry
 * visible characters.
 */
export function sendableText(draft: string): string {
  const trimmed = draft.trim()
  return trimmed.replace(INVISIBLE, '') ? trimmed : ''
}
