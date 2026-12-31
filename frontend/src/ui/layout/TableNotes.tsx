import { type ReactNode, useEffect, useId, useRef, useState } from 'react'
import { useEscapeLayer } from '@/ui/escapeStack'
import { Icon } from '@/ui/icons'
import { testId } from '@/utils/testId'
import styles from './TableNotes.module.css'

export interface TableNotesProps {
  /** Accessible name of the toggle and the panel. */
  label: string
  /** Something in the notes matters now: the toggle shows a dot. */
  flagged?: boolean
  /** Side of the toggle the panel opens on. Default up, for a bottom seat. */
  placement?: 'up' | 'down'
  /** Test id prefix: `<tid>-toggle` on the button, `<tid>` on the panel. */
  tid: string
  children: ReactNode
}

/**
 * Small disclosure for a table's secondary text (limits, legends, reminders),
 * so it does not need a permanent panel. A round info button that opens a
 * panel over the table; outside press, Escape or the button close it.
 */
export function TableNotes({
  label,
  flagged = false,
  placement = 'up',
  tid,
  children,
}: TableNotesProps) {
  const [open, setOpen] = useState(false)
  const panelId = useId()
  const rootRef = useRef<HTMLDivElement | null>(null)

  useEffect(() => {
    if (!open) return
    const onDown = (e: PointerEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', onDown)
    return () => document.removeEventListener('pointerdown', onDown)
  }, [open])

  return (
    <div ref={rootRef} className={styles.notes}>
      {open && <EscapeLayer onEscape={() => setOpen(false)} />}
      <button
        type='button'
        className={styles.toggle}
        onKeyDown={e => {
          // Keeps a game's own document Escape handler (cancel a move) out of it.
          if (e.key === 'Escape' && open) {
            e.stopPropagation()
            setOpen(false)
          }
        }}
        aria-expanded={open}
        aria-controls={panelId}
        aria-label={label}
        title={label}
        data-flagged={flagged || undefined}
        onClick={() => setOpen(o => !o)}
        {...testId(`${tid}-toggle`)}
      >
        <Icon name='info' size='lg' />
      </button>
      <section
        id={panelId}
        className={styles.panel}
        data-placement={placement}
        aria-label={label}
        hidden={!open}
        {...testId(tid)}
      >
        {children}
      </section>
    </div>
  )
}

/** Mounted only while the panel is open, as the escape stack expects. */
function EscapeLayer({ onEscape }: { onEscape: () => void }) {
  useEscapeLayer(onEscape)
  return null
}
