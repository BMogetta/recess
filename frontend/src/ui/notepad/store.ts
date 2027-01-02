import { create } from 'zustand'
import {
  discardSessionNotes,
  loadMode,
  loadNote,
  type NotepadMode,
  saveMode,
  saveNote,
} from './storage'

/** DOM id of the navbar toggle; focus returns to it when the notepad closes. */
export const NOTEPAD_TOGGLE_ID = 'notepad-toggle'
/** DOM id of the open notepad, for the toggle's `aria-controls`. */
export const NOTEPAD_PANEL_ID = 'notepad-panel'

interface NotepadState {
  /** Open or closed; not kept across reloads, kept across navigation. */
  open: boolean
  text: string
  mode: NotepadMode
  /**
   * What the next panel to mount focuses, once: the text field on open, the
   * mode toggle after a mode switch (the panel moves to another place).
   * Null otherwise, so a remount for layout (crossing 768px) takes no focus.
   */
  focusOnMount: 'field' | 'mode' | null
  /** Docks nested inside the root one (the dev games preview's stage). */
  innerDocks: number
}

/** The notepad's state before anything happened this page load. */
export function initialNotepadState(): NotepadState {
  discardSessionNotes()
  return { open: false, text: loadNote(), mode: loadMode(), focusOnMount: null, innerDocks: 0 }
}

/** The one global notepad: the note, its mode and whether it is open. */
export const useNotepad = create<NotepadState>(initialNotepadState)

export function openNotepad(): void {
  useNotepad.setState({ open: true, focusOnMount: 'field' })
}

/** Closes the notepad, sending focus back to the navbar toggle if it was inside. */
export function closeNotepad(): void {
  const panel = document.getElementById(NOTEPAD_PANEL_ID)
  if (panel?.contains(document.activeElement)) {
    document.getElementById(NOTEPAD_TOGGLE_ID)?.focus()
  }
  useNotepad.setState({ open: false })
}

/** The focus request of the panel that just mounted, cleared as it is read. */
export function takeFocusRequest(): NotepadState['focusOnMount'] {
  const request = useNotepad.getState().focusOnMount
  if (request) useNotepad.setState({ focusOnMount: null })
  return request
}

export function toggleNotepad(): void {
  if (useNotepad.getState().open) closeNotepad()
  else openNotepad()
}

export function setNotepadText(text: string): void {
  useNotepad.setState({ text })
  saveNote(text)
}

export function setNotepadMode(mode: NotepadMode): void {
  useNotepad.setState({ mode, focusOnMount: 'mode' })
  saveMode(mode)
}

/** Registers a dock nested in the root one while it is mounted; returns the cleanup. */
export function registerInnerDock(): () => void {
  useNotepad.setState(s => ({ innerDocks: s.innerDocks + 1 }))
  return () => useNotepad.setState(s => ({ innerDocks: s.innerDocks - 1 }))
}
