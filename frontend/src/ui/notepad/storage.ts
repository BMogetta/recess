// A player's table notes are a per-device convenience: they live in
// localStorage only, one entry per game session, and never leave the
// browser. Storage can be missing or full (private mode), so every access
// is guarded and the notepad then works for the page's lifetime only.

const PREFIX = 'recess:notepad:'

/**
 * Entries untouched for this long are dropped on the next game screen, so
 * a session that ended while the tab was closed does not leave its notes
 * behind for good.
 */
export const NOTES_MAX_AGE_MS = 7 * 24 * 60 * 60 * 1000

/** Longest note the textarea accepts, so one entry stays small. */
export const MAX_NOTES_LENGTH = 5000

interface StoredNotes {
  text: string
  updatedAt: number
}

function keyOf(sessionId: string): string {
  return `${PREFIX}${sessionId}`
}

function parse(raw: string | null): StoredNotes | null {
  if (!raw) return null
  try {
    const value: unknown = JSON.parse(raw)
    if (
      typeof value === 'object' &&
      value !== null &&
      typeof (value as StoredNotes).text === 'string' &&
      typeof (value as StoredNotes).updatedAt === 'number'
    ) {
      return value as StoredNotes
    }
  } catch {
    // Not ours or corrupted: treated as no notes.
  }
  return null
}

/** The notes kept on this device for a session, or an empty string. */
export function loadNotes(sessionId: string): string {
  try {
    return parse(localStorage.getItem(keyOf(sessionId)))?.text ?? ''
  } catch {
    return ''
  }
}

/** Keeps the notes of a session; empty notes remove the entry. */
export function saveNotes(sessionId: string, text: string, now = Date.now()): void {
  try {
    if (text === '') localStorage.removeItem(keyOf(sessionId))
    else localStorage.setItem(keyOf(sessionId), JSON.stringify({ text, updatedAt: now }))
  } catch {
    // Storage unavailable or full: the notes last until the page unloads.
  }
}

/** Drops the notes of a session. */
export function clearNotes(sessionId: string): void {
  try {
    localStorage.removeItem(keyOf(sessionId))
  } catch {
    // Nothing stored if storage is unavailable.
  }
}

/** Drops every notes entry older than `NOTES_MAX_AGE_MS` or unreadable. */
export function pruneNotes(now = Date.now()): void {
  try {
    const stale: string[] = []
    for (let i = 0; i < localStorage.length; i++) {
      const key = localStorage.key(i)
      if (!key?.startsWith(PREFIX)) continue
      const notes = parse(localStorage.getItem(key))
      if (!notes || now - notes.updatedAt > NOTES_MAX_AGE_MS) stale.push(key)
    }
    for (const key of stale) localStorage.removeItem(key)
  } catch {
    // Storage unavailable: nothing to prune.
  }
}
