import { type ReactNode, useEffect, useId, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { testId } from '@/utils/testId'
import styles from '../Room.module.css'

const FOCUSABLE =
  'button:not(:disabled), select:not(:disabled), input:not(:disabled), textarea:not(:disabled), a[href], [tabindex]:not([tabindex="-1"])'

interface Props {
  /** DOM id the opening button points at with aria-controls. */
  id: string
  title: string
  /** Closes the panel. `returnFocus` is true when the keyboard closed it. */
  onClose: (returnFocus: boolean) => void
  /** The stacked layout shows a modal sheet: focus stays inside it. */
  modal?: boolean
  children: ReactNode
}

/**
 * Overlay panel for the room's tools (settings, add bot, invite, chat on
 * small screens). On wide screens it covers the side column; on small screens
 * it is a bottom sheet. It always sits in its own z-layer, so opening it never
 * moves the seats or the toolbar. Escape, the close button and a click outside
 * close it.
 */
export function RoomPanel({ id, title, onClose, modal = false, children }: Props) {
  const { t } = useTranslation()
  const titleId = useId()
  const panelRef = useRef<HTMLDivElement>(null)

  // Start on the first control unless the content already took focus
  // (the add-bot select and the chat input focus themselves).
  useEffect(() => {
    const panel = panelRef.current
    if (!panel || panel.contains(document.activeElement)) return
    const body = panel.querySelector<HTMLElement>('[data-panel-body]')
    const first = body?.querySelector<HTMLElement>(FOCUSABLE)
    ;(first ?? panel).focus()
  }, [])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (modal && e.key === 'Tab') {
        trapTab(e)
        return
      }
      // Inner handlers (menus, IME composition) get the key first.
      if (e.key !== 'Escape' || e.defaultPrevented || e.isComposing) return
      onClose(true)
    }
    function trapTab(e: KeyboardEvent) {
      const panel = panelRef.current
      if (!panel) return
      // A popover opened from the panel (the emoji picker) is portaled to
      // <body>; it handles its own Tab and hands focus back to its trigger.
      if (document.activeElement?.closest('[data-popover]')) return
      const focusable = Array.from(panel.querySelectorAll<HTMLElement>(FOCUSABLE))
      if (focusable.length === 0) return
      const first = focusable[0]
      const last = focusable[focusable.length - 1]
      const inside = panel.contains(document.activeElement)
      if (e.shiftKey && (document.activeElement === first || !inside)) {
        e.preventDefault()
        last.focus()
      } else if (!e.shiftKey && (document.activeElement === last || !inside)) {
        e.preventDefault()
        first.focus()
      }
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [onClose, modal])

  return (
    <>
      <button
        type='button'
        className={styles.popoverBackdrop}
        tabIndex={-1}
        aria-label={t('common.close')}
        onClick={() => onClose(false)}
      />
      <div
        id={id}
        ref={panelRef}
        className={styles.popover}
        role='dialog'
        aria-modal={modal || undefined}
        aria-labelledby={titleId}
        tabIndex={-1}
        {...testId('room-panel')}
      >
        <div className={styles.panelHeader}>
          <h2 id={titleId} className={styles.panelTitle}>
            {title}
          </h2>
          <button
            type='button'
            className={styles.iconBtn}
            onClick={() => onClose(true)}
            aria-label={t('common.close')}
            title={t('common.close')}
            {...testId('room-panel-close')}
          >
            <svg
              aria-hidden='true'
              width='14'
              height='14'
              viewBox='0 0 24 24'
              fill='none'
              stroke='currentColor'
              strokeWidth='2'
              strokeLinecap='round'
            >
              <path d='M6 6l12 12M18 6L6 18' />
            </svg>
          </button>
        </div>
        <div className={styles.panelBody} data-panel-body=''>
          {children}
        </div>
      </div>
    </>
  )
}
