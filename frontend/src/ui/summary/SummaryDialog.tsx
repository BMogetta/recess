import { type ReactNode, useEffect, useId, useRef } from 'react'
import { ModalOverlay } from '@/ui/ModalOverlay'
import { testId as makeTestId } from '@/utils/testId'
import styles from './SummaryDialog.module.css'

/** Accent of the headline. Decorative only: the headline text carries the result. */
export type SummaryTone = 'win' | 'loss' | 'draw' | 'neutral'

export interface SummaryDialogProps {
  /** Small line above the headline ("Round 3 complete", "Match over"). */
  kicker: string
  /** The result in words: who won, or that it was a draw. */
  title: string
  /** Why it ended that way ("Three adjacent posts"). */
  reason?: string | null
  tone?: SummaryTone
  /** Game-specific body: final board, scores, tokens. */
  children?: ReactNode
  /** Result line under the headline: the rating change (ranked) or a solo score. */
  rating?: ReactNode
  /** Buttons: continue, rematch, back to lobby. */
  actions: ReactNode
  /** Extra content under the actions (an auto-dismiss progress bar). */
  footer?: ReactNode
  /** Escape and backdrop click. */
  onClose: () => void
  /** Test id of the dialog; parts get `<testId>-title`, `-reason`, `-body`, `-actions`. */
  testId?: string
}

/**
 * Shared end of round and end of match summary. Built on `ModalOverlay`
 * (portaled out of the game viewport, focus trap, Escape and backdrop close,
 * focus back to the opener), so a game only provides its body. The headline
 * and reason sit in a polite live region and also name and describe the
 * dialog, so a screen reader hears the result when focus moves in.
 *
 * Focus starts on the headline, not on an action: the dialog opens on its
 * own when a game ends, and a key press meant for the board must not land on
 * Back to lobby or Continue.
 */
export function SummaryDialog({
  kicker,
  title,
  reason,
  tone = 'neutral',
  children,
  rating,
  actions,
  footer,
  onClose,
  testId,
}: SummaryDialogProps) {
  const kickerId = useId()
  const titleId = useId()
  const reasonId = useId()
  const tid = (suffix: string) => (testId ? makeTestId(`${testId}${suffix}`) : {})
  const titleRef = useRef<HTMLHeadingElement>(null)

  // Runs before ModalOverlay's own initial focus, which keeps it.
  useEffect(() => {
    titleRef.current?.focus({ preventScroll: true })
  }, [])

  return (
    <ModalOverlay onClose={onClose} className={styles.overlay}>
      <div
        className={styles.dialog}
        role='dialog'
        aria-modal='true'
        aria-labelledby={`${kickerId} ${titleId}`}
        aria-describedby={reason ? reasonId : undefined}
        data-tone={tone}
        {...tid('')}
      >
        <header className={styles.header} aria-live='polite' aria-atomic='true'>
          <span className={styles.kicker} id={kickerId}>
            {kicker}
          </span>
          <h2 ref={titleRef} tabIndex={-1} className={styles.title} id={titleId} {...tid('-title')}>
            {title}
          </h2>
          {reason && (
            <p className={styles.reason} id={reasonId} {...tid('-reason')}>
              {reason}
            </p>
          )}
        </header>

        {children && (
          <div className={styles.body} {...tid('-body')}>
            {children}
          </div>
        )}

        {rating && (
          // Polite: the rating arrives a moment after the dialog opens.
          <div className={styles.rating} aria-live='polite' {...tid('-rating')}>
            {rating}
          </div>
        )}

        <footer className={styles.footer}>
          <div className={styles.actions} {...tid('-actions')}>
            {actions}
          </div>
          {footer}
        </footer>
      </div>
    </ModalOverlay>
  )
}
