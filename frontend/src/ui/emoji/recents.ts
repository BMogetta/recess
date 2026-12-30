import type { EmojiWithSkins } from './skinTone'

// Recently used emoji are a per-device convenience, kept in localStorage.
// Entries hold the untoned emoji plus its toned variants, so the row shows
// and inserts the sender's current tone without waiting for emoji data.
const RECENTS_KEY = 'recess:emoji-recents'

/** Two rows of the picker grid. */
export const MAX_RECENTS = 16

function isEntry(v: unknown): v is EmojiWithSkins {
  return (
    typeof v === 'object' &&
    v !== null &&
    typeof (v as EmojiWithSkins).emoji === 'string' &&
    (v as EmojiWithSkins).emoji.length > 0
  )
}

export function loadRecents(): EmojiWithSkins[] {
  try {
    const raw = localStorage.getItem(RECENTS_KEY)
    const parsed: unknown = raw ? JSON.parse(raw) : []
    return Array.isArray(parsed) ? parsed.filter(isEntry).slice(0, MAX_RECENTS) : []
  } catch {
    return []
  }
}

/** Moves `entry` to the front, dropping duplicates and the oldest overflow. */
export function addRecent(list: EmojiWithSkins[], entry: EmojiWithSkins): EmojiWithSkins[] {
  return [entry, ...list.filter(e => e.emoji !== entry.emoji)].slice(0, MAX_RECENTS)
}

export function saveRecents(list: EmojiWithSkins[]): void {
  try {
    localStorage.setItem(RECENTS_KEY, JSON.stringify(list))
  } catch {
    // Storage unavailable (private mode): recents last for this session only.
  }
}
