import { type RefObject, useCallback, useEffect, useId, useRef, useState } from 'react'
import { GLOBAL_HOTKEYS, useActionHotkeys } from '@/ui/shortcuts'
import { clearNotes, loadNotes, pruneNotes, saveNotes } from './storage'

export interface UseTableNotepadOptions {
  /** The game session the notes belong to. */
  sessionId: string
  /**
   * The session is over: the stored copy is dropped and nothing is saved
   * any more. The text stays on screen until the player leaves the page.
   */
  ended: boolean
  /** Whether the notepad can open now (the board is on screen). Default true. */
  enabled?: boolean
}

export interface TableNotepad {
  open: boolean
  text: string
  ended: boolean
  /** Whether the notepad can open now. The top bar hides its button otherwise. */
  enabled: boolean
  /** Id of the panel, for the toggle's `aria-controls`. */
  panelId: string
  /** The toggle; focus returns to it when the panel closes with focus inside. */
  triggerRef: RefObject<HTMLButtonElement | null>
  panelRef: RefObject<HTMLElement | null>
  toggle: () => void
  close: () => void
  setText: (text: string) => void
}

/**
 * State of the private table notepad: free text the player writes, kept on
 * this device per game session and never sent anywhere. Registers the
 * rebindable `global.notepad` key while the game screen is mounted.
 */
export function useTableNotepad({
  sessionId,
  ended,
  enabled = true,
}: UseTableNotepadOptions): TableNotepad {
  const [open, setOpen] = useState(false)
  const [notes, setNotes] = useState(() => ({ sessionId, text: loadNotes(sessionId) }))
  const panelId = useId()
  const triggerRef = useRef<HTMLButtonElement | null>(null)
  const panelRef = useRef<HTMLElement | null>(null)

  // The game screen remounts per session, but a caller that keeps this hook
  // mounted across sessions must not show one session's notes in another.
  let text = notes.text
  if (notes.sessionId !== sessionId) {
    text = loadNotes(sessionId)
    setNotes({ sessionId, text })
  }

  useEffect(() => pruneNotes(), [])

  // A pause hides the board: close the notepad, so it does not reopen and
  // take focus on its own when the game resumes.
  useEffect(() => {
    if (!enabled) setOpen(false)
  }, [enabled])

  useEffect(() => {
    if (ended) clearNotes(sessionId)
  }, [ended, sessionId])

  const setText = useCallback(
    (next: string) => {
      setNotes({ sessionId, text: next })
      if (!ended) saveNotes(sessionId, next)
    },
    [sessionId, ended],
  )

  const close = useCallback(() => {
    if (panelRef.current?.contains(document.activeElement)) triggerRef.current?.focus()
    setOpen(false)
  }, [])

  const toggle = useCallback(() => {
    if (open) close()
    else setOpen(true)
  }, [open, close])

  useActionHotkeys([{ hotkey: GLOBAL_HOTKEYS['global.notepad'], run: toggle, enabled }])

  return {
    open: open && enabled,
    text,
    ended,
    enabled,
    panelId,
    triggerRef,
    panelRef,
    toggle,
    close,
    setText,
  }
}
