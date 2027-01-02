import { createContext, type ReactNode, useContext, useLayoutEffect } from 'react'
import { useMediaQuery } from '@/hooks/useMediaQuery'
import styles from './Notepad.module.css'
import { NotepadPanel } from './NotepadPanel'
import { registerInnerDock, useNotepad } from './store'

// Below this width there is no floating window: the notepad always docks.
const DOCK_ONLY = '(max-width: 768px)'

const InsideDock = createContext(false)

/**
 * The page area with the open notepad docked beside it: a column on the
 * right that takes layout space on wide screens (the page, a game table
 * included, shrinks to make room), a strip above the page at 768px and
 * below. The root layout wraps every page in one, which also renders the
 * floating window. A dock nested inside it (the dev games preview's stage,
 * below its stand-in header) takes the docked panel over while mounted, so
 * the column sits where it does on the real game page.
 */
export function NotepadDock({ children }: { children: ReactNode }) {
  const nested = useContext(InsideDock)
  const open = useNotepad(s => s.open)
  const mode = useNotepad(s => s.mode)
  const overridden = useNotepad(s => s.innerDocks > 0)
  const dockOnly = useMediaQuery(DOCK_ONLY)

  // Before paint, so the root dock never shows a second panel for a frame.
  useLayoutEffect(() => (nested ? registerInnerDock() : undefined), [nested])

  const floating = mode === 'floating' && !dockOnly
  const docked = open && !floating && (nested || !overridden)

  return (
    <InsideDock.Provider value={true}>
      <div className={styles.dock}>
        {/* First in the DOM, so focus order matches the strip above the page
            on narrow screens; CSS moves it to the right on wide ones. */}
        {docked && <NotepadPanel floating={false} canFloat={!dockOnly} />}
        {children}
        {open && floating && !nested && <NotepadPanel floating={true} canFloat={true} />}
      </div>
    </InsideDock.Provider>
  )
}
