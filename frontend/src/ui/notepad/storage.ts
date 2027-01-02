// The player's notes are a per-device convenience: one global note in
// localStorage that never leaves the browser, plus how the notepad window
// was left (docked or floating). Storage can be missing or full (private
// mode), so every access is guarded and the notepad then works for the
// page's lifetime only.

import { loadStored, saveStored } from '@/ui/floating'

/** Key of the note's text. */
export const NOTE_KEY = 'recess:notes'
/** Key of the notepad mode. */
export const MODE_KEY = 'recess:notes:mode'
/** Key of the floating window's position and size (ui/floating). */
export const WINDOW_KEY = 'recess:notes:window'

// Notes used to be kept per game session under this prefix; those entries
// are dropped the first time the global notepad loads.
const SESSION_PREFIX = 'recess:notepad:'

/** Longest note the textarea accepts, so the entry stays small. */
export const MAX_NOTES_LENGTH = 5000

/**
 * Pinned: docked beside the page, taking layout space. Floating: a window
 * over the page, dragged and resized by the player.
 */
export type NotepadMode = 'pinned' | 'floating'

/** The note kept on this device, or an empty string. */
export function loadNote(): string {
  try {
    return localStorage.getItem(NOTE_KEY) ?? ''
  } catch {
    return ''
  }
}

/** Keeps the note; an empty note removes the entry. */
export function saveNote(text: string): void {
  try {
    if (text === '') localStorage.removeItem(NOTE_KEY)
    else localStorage.setItem(NOTE_KEY, text)
  } catch {
    // Storage unavailable or full: the note lasts until the page unloads.
  }
}

const asMode = (v: unknown): NotepadMode | null => (v === 'pinned' || v === 'floating' ? v : null)

/** The mode the notepad was left in; pinned the first time. */
export function loadMode(): NotepadMode {
  return loadStored(MODE_KEY, asMode) ?? 'pinned'
}

export function saveMode(mode: NotepadMode): void {
  saveStored(MODE_KEY, mode)
}

/** Drops the notes the per-session notepad left on this device. */
export function discardSessionNotes(): void {
  try {
    const stale: string[] = []
    for (let i = 0; i < localStorage.length; i++) {
      const key = localStorage.key(i)
      if (key?.startsWith(SESSION_PREFIX)) stale.push(key)
    }
    for (const key of stale) localStorage.removeItem(key)
  } catch {
    // Storage unavailable: nothing to drop.
  }
}
