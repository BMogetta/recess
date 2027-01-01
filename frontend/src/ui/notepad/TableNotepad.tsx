import { type ReactNode, useEffect, useId, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { useEscapeLayer } from '@/ui/escapeStack'
import { Icon } from '@/ui/icons'
import { testId } from '@/utils/testId'
import { MAX_NOTES_LENGTH } from './storage'
import styles from './TableNotepad.module.css'
import type { TableNotepad } from './useTableNotepad'

/**
 * The game area with the notepad beside it. The panel takes layout space
 * instead of floating, so the table shrinks to make room and the notepad
 * never covers the board or the hand: a column on the right of wide
 * screens, a strip above the table on tablets and phones.
 */
export function NotepadRow({ notepad, children }: { notepad: TableNotepad; children: ReactNode }) {
  return (
    <div className={styles.row} data-notepad-open={notepad.open || undefined}>
      {children}
      {notepad.open && <NotepadPanel notepad={notepad} />}
    </div>
  )
}

function NotepadPanel({ notepad }: { notepad: TableNotepad }) {
  const { t } = useTranslation()
  const titleId = useId()
  const fieldId = useId()
  const fieldRef = useRef<HTMLTextAreaElement | null>(null)

  useEscapeLayer(notepad.close)

  // Opening the notepad is asking to write in it.
  useEffect(() => {
    const field = fieldRef.current
    if (!field) return
    field.focus()
    field.setSelectionRange(field.value.length, field.value.length)
  }, [])

  return (
    <aside
      id={notepad.panelId}
      ref={notepad.panelRef}
      className={styles.panel}
      aria-labelledby={titleId}
      {...testId('notepad')}
    >
      <div className={styles.head}>
        <label id={titleId} htmlFor={fieldId} className={styles.title}>
          <Icon name='notepad' size='sm' />
          {t('notepad.title')}
        </label>
        <button
          type='button'
          className={`btn btn-ghost btn-sm ${styles.close}`}
          onClick={notepad.close}
          aria-label={t('notepad.close')}
          title={t('notepad.close')}
          {...testId('notepad-close')}
        >
          <Icon name='close' />
        </button>
      </div>
      <textarea
        ref={fieldRef}
        id={fieldId}
        className={`input ${styles.field}`}
        value={notepad.text}
        onChange={e => notepad.setText(e.target.value)}
        maxLength={MAX_NOTES_LENGTH}
        placeholder={t('notepad.placeholder')}
        aria-describedby={`${fieldId}-hint`}
        {...testId('notepad-text')}
      />
      <p id={`${fieldId}-hint`} className={styles.hint}>
        {notepad.ended ? t('notepad.endedHint') : t('notepad.privateHint')}
      </p>
    </aside>
  )
}
