import { type ReactNode, useEffect, useId, useRef } from 'react'
import { useTranslation } from 'react-i18next'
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
    <div className={styles.row}>
      {/* First in the DOM, so focus order matches the strip above the table
          on narrow screens; CSS moves it to the right on wide ones. */}
      {notepad.open && <NotepadPanel notepad={notepad} />}
      {children}
    </div>
  )
}

function NotepadPanel({ notepad }: { notepad: TableNotepad }) {
  const { t } = useTranslation()
  const titleId = useId()
  const fieldId = useId()
  const fieldRef = useRef<HTMLTextAreaElement | null>(null)

  // Opening the notepad is asking to write in it. Not on touch screens,
  // where focus raises the on-screen keyboard over the hand: a tap does.
  useEffect(() => {
    const field = fieldRef.current
    if (!field || window.matchMedia?.('(pointer: coarse)').matches) return
    field.focus()
    field.setSelectionRange(field.value.length, field.value.length)
  }, [])

  return (
    <aside
      id={notepad.panelId}
      ref={notepad.panelRef}
      className={styles.panel}
      aria-labelledby={titleId}
      // The notepad sits beside the table, not over it, so it is not an
      // Escape stack layer: Escape closes it only from inside, and the
      // game's own Escape (cancel a move) keeps working elsewhere.
      onKeyDown={e => {
        if (e.key === 'Escape' && !e.defaultPrevented && !e.nativeEvent.isComposing) {
          e.preventDefault()
          notepad.close()
        }
      }}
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
      <p id={`${fieldId}-hint`} className={styles.hint} aria-live='polite'>
        {notepad.ended ? t('notepad.endedHint') : t('notepad.privateHint')}
      </p>
    </aside>
  )
}
