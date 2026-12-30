import { useEffect } from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'
import styles from './ModalOverlay.module.css'

interface Props {
  onClose: () => void
  children: React.ReactNode
  className?: string
}

/**
 * Accessible modal backdrop. Renders:
 * - A visually-hidden button covering the backdrop to handle click-to-dismiss
 * - Escape key listener for keyboard dismiss
 *
 * Usage:
 *   <ModalOverlay onClose={handleClose}>
 *     <div className={styles.panel} role="dialog" aria-modal="true">
 *       ...
 *     </div>
 *   </ModalOverlay>
 */
export function ModalOverlay({ onClose, children, className }: Props) {
  const { t } = useTranslation()
  useEffect(() => {
    function handleKeyDown(e: KeyboardEvent) {
      // A popover open above this modal handles its own Escape first.
      if (e.key === 'Escape' && !e.defaultPrevented) {
        onClose()
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [onClose])

  // Portaled to <body>: a size container (the in-game GameViewport) would
  // otherwise become the containing block of this fixed overlay and clip it.
  return createPortal(
    <div className={`${styles.overlay} ${className ?? ''}`}>
      <button
        type='button'
        className={styles.backdrop}
        onClick={onClose}
        aria-label={t('common.closeDialog')}
        tabIndex={-1}
      />
      {children}
    </div>,
    document.body,
  )
}
