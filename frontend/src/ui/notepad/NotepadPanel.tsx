import { useEffect, useId, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { FloatingResizeHandles, type Size, useFloatingWindow } from '@/ui/floating'
import { Icon } from '@/ui/icons'
import { testId } from '@/utils/testId'
import styles from './Notepad.module.css'
import { MAX_NOTES_LENGTH, WINDOW_KEY } from './storage'
import {
  closeNotepad,
  NOTEPAD_PANEL_ID,
  setNotepadMode,
  setNotepadText,
  takeFocusRequest,
  useNotepad,
} from './store'

/** Smallest floating window that still leaves a few lines to write in. */
export const NOTEPAD_MIN_SIZE: Size = { width: 240, height: 200 }
const DEFAULT_SIZE: Size = { width: 320, height: 360 }
const EDGE = 16
// Below the navbar on first open, so the window does not cover its toggle.
const DEFAULT_TOP = 80

interface Props {
  /** Docked in the page's layout, or floating over it. */
  floating: boolean
  /** Whether the mode toggle is offered (not below 768px, where it always docks). */
  canFloat: boolean
}

/** The open notepad, docked beside the page or floating in its own window. */
export function NotepadPanel({ floating, canFloat }: Props) {
  return floating ? <FloatingNotepad /> : <NotepadBody floating={false} canFloat={canFloat} />
}

function FloatingNotepad() {
  const win = useFloatingWindow({
    storageKey: WINDOW_KEY,
    initial: vp => ({
      ...DEFAULT_SIZE,
      x: vp.width - DEFAULT_SIZE.width - EDGE,
      y: DEFAULT_TOP,
    }),
    minSize: NOTEPAD_MIN_SIZE,
    resizable: true,
    // A click on the title (it focuses the field) stays a click.
    dragThreshold: 4,
  })
  const { x, y, width, height } = win.rect
  return (
    <NotepadBody
      floating={true}
      canFloat={true}
      win={win}
      style={{ left: x, top: y, width, height }}
    />
  )
}

interface BodyProps {
  floating: boolean
  canFloat: boolean
  win?: ReturnType<typeof useFloatingWindow>
  style?: React.CSSProperties
}

function NotepadBody({ floating, canFloat, win, style }: BodyProps) {
  const { t } = useTranslation()
  const text = useNotepad(s => s.text)
  const titleId = useId()
  const fieldId = useId()
  const fieldRef = useRef<HTMLTextAreaElement | null>(null)
  const modeRef = useRef<HTMLButtonElement | null>(null)

  // Opening the notepad is asking to write in it; after a mode switch the
  // panel moved, so focus goes back to the toggle the player pressed. Not
  // the field on touch screens, where focus raises the on-screen keyboard.
  useEffect(() => {
    const request = takeFocusRequest()
    if (request === 'mode' && modeRef.current) {
      modeRef.current.focus()
      return
    }
    const field = fieldRef.current
    if (request !== 'field' || !field || window.matchMedia?.('(pointer: coarse)').matches) return
    field.focus()
    field.setSelectionRange(field.value.length, field.value.length)
  }, [])

  const { onKeyDown: moveWithKeys, ...dragProps } = win?.handleProps ?? { onKeyDown: undefined }

  return (
    <aside
      id={NOTEPAD_PANEL_ID}
      className={styles.panel}
      data-mode={floating ? 'floating' : 'pinned'}
      style={style}
      aria-labelledby={titleId}
      // The notepad is not an Escape stack layer: Escape closes it only from
      // inside, so a game's own Escape (cancel a move) keeps working
      // elsewhere, with the notepad docked or floating.
      onKeyDown={e => {
        if (e.key === 'Escape' && !e.defaultPrevented && !e.nativeEvent.isComposing) {
          e.preventDefault()
          closeNotepad()
        }
      }}
      {...testId('notepad')}
    >
      <div
        className={styles.head}
        data-draggable={floating || undefined}
        {...(floating ? dragProps : {})}
        {...testId('notepad-head')}
      >
        {floating && (
          <button
            type='button'
            className={`btn btn-ghost btn-sm ${styles.iconAction} ${styles.grip}`}
            data-floating-handle=''
            onKeyDown={moveWithKeys}
            aria-label={t('notepad.move')}
            title={t('notepad.move')}
            {...testId('notepad-move')}
          >
            <Icon name='drag-handle' />
          </button>
        )}
        <label id={titleId} htmlFor={fieldId} className={styles.title}>
          <Icon name='notepad' size='sm' />
          {t('notepad.title')}
        </label>
        {canFloat && (
          <button
            ref={modeRef}
            type='button'
            className={`btn btn-ghost btn-sm ${styles.iconAction}`}
            onClick={() => setNotepadMode(floating ? 'pinned' : 'floating')}
            aria-pressed={!floating}
            aria-label={t('notepad.pin')}
            title={floating ? t('notepad.pinTitle') : t('notepad.floatTitle')}
            {...testId('notepad-mode')}
          >
            <Icon name={floating ? 'unpin' : 'pin'} />
          </button>
        )}
        <button
          type='button'
          className={`btn btn-ghost btn-sm ${styles.iconAction}`}
          onClick={closeNotepad}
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
        value={text}
        onChange={e => setNotepadText(e.target.value)}
        maxLength={MAX_NOTES_LENGTH}
        placeholder={t('notepad.placeholder')}
        aria-describedby={`${fieldId}-hint`}
        {...testId('notepad-text')}
      />
      <p id={`${fieldId}-hint`} className={styles.hint}>
        {t('notepad.privateHint')}
      </p>
      {win && <FloatingResizeHandles window={win} />}
    </aside>
  )
}
