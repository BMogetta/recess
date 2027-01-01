import { type ReactNode, useId } from 'react'
import { useTranslation } from 'react-i18next'
import { Icon } from '@/ui/icons'
import { ModalOverlay } from '@/ui/ModalOverlay'
import { testId } from '@/utils/testId'
import styles from './RevealDialog.module.css'

export interface RevealDialogProps {
  /** What was revealed, in words ("You sniffed sentinel's card"). */
  title: string
  /** The revealed piece (a card face, a crate) drawn large. */
  art?: ReactNode
  /** The revealed thing named in words, under the art. */
  caption: string
  /** Reveals still waiting behind this one. */
  waiting?: number
  onClose: () => void
}

/**
 * A private reveal the player reads at their own pace: only they see it, and
 * it stays until they close it (the close button, Escape or the backdrop),
 * however many moves the other players make meanwhile. It is a modal on
 * `ModalOverlay`, so while it is open the hand and the table shortcuts wait,
 * and focus returns to where it was when it closes.
 */
export function RevealDialog({ title, art, caption, waiting = 0, onClose }: RevealDialogProps) {
  const { t } = useTranslation()
  const titleId = useId()
  const captionId = useId()
  return (
    <ModalOverlay onClose={onClose}>
      <div
        className={styles.dialog}
        role='dialog'
        aria-modal='true'
        aria-labelledby={titleId}
        aria-describedby={captionId}
        {...testId('reveal-dialog')}
      >
        <p className={styles.kicker}>
          <Icon name='eye' size='sm' />
          {t('game.reveal.kicker')}
        </p>
        <h2 id={titleId} className={styles.title}>
          {title}
        </h2>
        {art && (
          <div className={styles.art} aria-hidden='true'>
            {art}
          </div>
        )}
        <p id={captionId} className={styles.caption} {...testId('reveal-caption')}>
          {caption}
        </p>
        {waiting > 0 && (
          <p className={styles.waiting}>{t('game.reveal.waiting', { count: waiting })}</p>
        )}
        <div className={styles.actions}>
          <button
            type='button'
            className='btn btn-primary'
            onClick={onClose}
            {...testId('reveal-close')}
          >
            {t('game.reveal.close')}
          </button>
        </div>
      </div>
    </ModalOverlay>
  )
}
