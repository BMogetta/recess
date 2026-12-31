import { type ReactNode, useId } from 'react'
import { useTranslation } from 'react-i18next'
import { ModalOverlay } from '@/ui/ModalOverlay'
import { testId as makeTestId } from '@/utils/testId'
import styles from './ConfirmDialog.module.css'

export interface ConfirmDialogProps {
  title: string
  message: ReactNode
  confirmLabel: string
  /** Confirm button text while `pending`. Defaults to `confirmLabel`. */
  pendingLabel?: string
  /** Defaults to the common "Cancel". */
  cancelLabel?: string
  /** Styles the confirm button as destructive. Defaults to true. */
  danger?: boolean
  /** Disables both buttons and ignores dismissal while the action runs. */
  pending?: boolean
  onConfirm: () => void
  onCancel: () => void
  /**
   * Test id of the dialog; the buttons get `<testId>-confirm` and
   * `<testId>-cancel`.
   */
  testId?: string
}

/**
 * Modal confirmation for a destructive or hard to undo action, on
 * `ModalOverlay` (focus trap, Escape and backdrop cancel, focus back to the
 * opener). Cancel comes first, so it takes the initial focus. It stacks
 * above popovers (`--z-confirm`), so a panel such as the friends list can
 * open it from inside itself.
 */
export function ConfirmDialog({
  title,
  message,
  confirmLabel,
  pendingLabel,
  cancelLabel,
  danger = true,
  pending = false,
  onConfirm,
  onCancel,
  testId,
}: ConfirmDialogProps) {
  const { t } = useTranslation()
  const titleId = useId()
  const messageId = useId()
  const tid = (suffix: string) => (testId ? makeTestId(`${testId}${suffix}`) : {})

  return (
    <ModalOverlay
      className={styles.overlay}
      onClose={() => {
        if (!pending) onCancel()
      }}
    >
      <div
        className={styles.dialog}
        role='alertdialog'
        aria-modal='true'
        aria-labelledby={titleId}
        aria-describedby={messageId}
        {...tid('')}
      >
        <h2 id={titleId} className={styles.title}>
          {title}
        </h2>
        <div id={messageId} className={styles.message}>
          {message}
        </div>
        <div className={styles.actions}>
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            onClick={onCancel}
            disabled={pending}
            {...tid('-cancel')}
          >
            {cancelLabel ?? t('common.cancel')}
          </button>
          <button
            type='button'
            className={`btn btn-sm ${danger ? 'btn-danger' : 'btn-primary'}`}
            onClick={onConfirm}
            disabled={pending}
            {...tid('-confirm')}
          >
            {pending ? (pendingLabel ?? confirmLabel) : confirmLabel}
          </button>
        </div>
      </div>
    </ModalOverlay>
  )
}
