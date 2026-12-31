import { useId, useState } from 'react'
import { ModalOverlay } from '@/ui/ModalOverlay'
import { testId } from '@/utils/testId'
import styles from '../Admin.module.css'

/** Matches maxLength of the reason in the admin request schemas. */
export const MAX_REASON_LENGTH = 500

interface Props {
  title: string
  /** What the action does, shown above the reason field. */
  description: string
  confirmLabel: string
  /** Called with the trimmed reason; the dialog stays open until the caller closes it. */
  onConfirm: (reason: string) => void
  onCancel: () => void
  pending?: boolean
}

/**
 * Asks an admin why before an action the audit trail records with a reason
 * (unban, role change). Confirm stays disabled until the reason is not blank.
 */
export function ReasonDialog({
  title,
  description,
  confirmLabel,
  onConfirm,
  onCancel,
  pending = false,
}: Props) {
  const titleId = useId()
  const inputId = useId()
  const [reason, setReason] = useState('')
  const trimmed = reason.trim()

  return (
    <ModalOverlay
      onClose={() => {
        if (!pending) onCancel()
      }}
    >
      <form
        className={`card ${styles.dialog}`}
        role='dialog'
        aria-modal='true'
        aria-labelledby={titleId}
        onSubmit={e => {
          e.preventDefault()
          if (trimmed && !pending) onConfirm(trimmed)
        }}
        {...testId('reason-dialog')}
      >
        <h3 id={titleId}>{title}</h3>
        <p className={styles.muted}>{description}</p>
        <label className='label' htmlFor={inputId}>
          Reason
        </label>
        <textarea
          id={inputId}
          className='input'
          rows={3}
          required={true}
          maxLength={MAX_REASON_LENGTH}
          placeholder='Recorded in the audit log'
          value={reason}
          onChange={e => setReason(e.target.value)}
          {...testId('reason-input')}
        />
        <div className={styles.actionRow}>
          <button
            type='button'
            className='btn btn-ghost'
            onClick={onCancel}
            disabled={pending}
            {...testId('reason-cancel')}
          >
            Cancel
          </button>
          <button
            type='submit'
            className='btn btn-danger'
            disabled={!trimmed || pending}
            {...testId('reason-confirm')}
          >
            {confirmLabel}
          </button>
        </div>
      </form>
    </ModalOverlay>
  )
}
