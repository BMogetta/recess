import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { notifications } from '@/features/notifications/api'
import type { Notification } from '@/lib/api'
import { keys } from '@/lib/queryClient'
import { useAppStore } from '@/stores/store'
import { Icon } from '@/ui/icons'
import { focusAnchor, Popover, type PopoverAnchor } from '@/ui/popover'
import { useToast } from '@/ui/Toast'
import { catchToAppError } from '@/utils/errors'
import { NotificationItem } from './NotificationItem'
import styles from './NotificationsPanel.module.css'

interface NotificationsPanelProps {
  items: Notification[]
  onClose: () => void
  /** The bell button the panel hangs from. */
  anchor: PopoverAnchor
  id?: string
}

export function NotificationsPanel({ items, onClose, anchor, id }: NotificationsPanelProps) {
  const { t } = useTranslation()
  const player = useAppStore(s => s.player)!
  const queryClient = useQueryClient()
  const toast = useToast()
  const [pendingId, setPendingId] = useState<string | null>(null)

  const invalidate = () =>
    queryClient.invalidateQueries({ queryKey: keys.notifications(player.id) })

  const acceptMut = useMutation({
    mutationFn: (id: string) => notifications.accept(player.id, id),
    onError: e => toast.showError(catchToAppError(e)),
    onSettled: () => {
      invalidate()
      setPendingId(null)
    },
  })

  const declineMut = useMutation({
    mutationFn: (id: string) => notifications.decline(player.id, id),
    onError: e => toast.showError(catchToAppError(e)),
    onSettled: () => {
      invalidate()
      setPendingId(null)
    },
  })

  // Mark all unread as read when panel opens — but don't invalidate yet.
  // Invalidation happens on close so items remain visible for actions.
  const safeItems = items ?? []
  const markedRef = useRef(false)
  useEffect(() => {
    const unread = safeItems.filter(n => !n.read_at)
    if (unread.length === 0 || markedRef.current) return
    markedRef.current = true
    for (const n of unread) {
      notifications.markRead(player.id, n.id).catch(() => {})
    }
  }, [safeItems, player.id])

  function handleAccept(id: string) {
    setPendingId(id)
    acceptMut.mutate(id)
  }

  function handleDecline(id: string) {
    setPendingId(id)
    declineMut.mutate(id)
  }

  // Refresh the list (and the bell's unread badge) once the panel goes away,
  // however it closes: the bell toggling it shut never calls onClose.
  const invalidateRef = useRef(invalidate)
  invalidateRef.current = invalidate
  useEffect(
    () => () => {
      void invalidateRef.current()
    },
    [],
  )

  function handleClose() {
    onClose()
  }

  return (
    <Popover
      open={true}
      onClose={handleClose}
      anchor={anchor}
      id={id}
      placement='bottom-end'
      unstyled={true}
      className={styles.panel}
      testId='notifications-panel'
      aria-labelledby='notifications-title'
    >
      <div className={styles.header}>
        <h2 className={styles.title} id='notifications-title'>
          {t('notifications.title')}
        </h2>
        <button
          type='button'
          className={styles.closeBtn}
          onClick={() => {
            focusAnchor(anchor)
            handleClose()
          }}
          aria-label={t('common.closeDialog')}
        >
          <Icon name='close' />
        </button>
      </div>

      <div className={styles.list} aria-live='polite'>
        {safeItems.length === 0 ? (
          <p className={styles.empty}>{t('notifications.empty')}</p>
        ) : (
          safeItems.map(n => (
            <NotificationItem
              key={n.id}
              notification={n}
              onAccept={handleAccept}
              onDecline={handleDecline}
              pending={pendingId === n.id}
            />
          ))
        )}
      </div>
    </Popover>
  )
}
