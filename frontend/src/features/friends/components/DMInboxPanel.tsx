import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { type DMConversation as DMConversationType, dmConversations } from '@/features/friends/api'
import { keys } from '@/lib/queryClient'
import { useAppStore } from '@/stores/store'
import { Avatar } from '@/ui/avatar'
import { Icon } from '@/ui/icons'
import { focusAnchor, Popover, type PopoverAnchor } from '@/ui/popover'
import { testId } from '@/utils/testId'
import { DMConversation } from './DMConversation'
import styles from './DMInboxPanel.module.css'

/** DOM id of the header envelope button the inbox hangs from. */
export const DM_INBOX_ANCHOR_ID = 'header-dm-inbox-btn'

const defaultAnchor: PopoverAnchor = () => document.getElementById(DM_INBOX_ANCHOR_ID)

interface DMInboxPanelProps {
  onClose: () => void
  initialTarget?: string | null
  /**
   * Element the inbox hangs from. Defaults to the header envelope, also when
   * the inbox opens from elsewhere (a player menu, the friends list).
   */
  anchor?: PopoverAnchor
}

export function DMInboxPanel({
  onClose,
  initialTarget,
  anchor = defaultAnchor,
}: DMInboxPanelProps) {
  const { t } = useTranslation()
  const player = useAppStore(s => s.player)!
  const [selectedId, setSelectedId] = useState<string | null>(initialTarget ?? null)
  const [selectedUsername, setSelectedUsername] = useState('')

  const { data: conversations = [] } = useQuery({
    queryKey: keys.dmConversations(player.id),
    queryFn: () => dmConversations.list(player.id),
    refetchInterval: 15_000,
  })

  const safeConversations = conversations ?? []

  if (selectedId) {
    const selected = safeConversations.find(c => c.other_player_id === selectedId)
    const name = selectedUsername || selected?.other_username || t('common.player')
    return (
      <Popover
        key='conversation'
        open={true}
        onClose={onClose}
        anchor={anchor}
        placement='bottom-end'
        unstyled={true}
        className={styles.panel}
        testId='dm-conversation-panel'
        aria-labelledby='dm-conversation-title'
      >
        <DMConversation
          otherPlayerId={selectedId}
          otherUsername={name}
          otherAvatar={selected ? (selected.other_avatar ?? null) : undefined}
          titleId='dm-conversation-title'
          onBack={() => setSelectedId(null)}
          onOpenProfile={onClose}
        />
      </Popover>
    )
  }

  return (
    <Popover
      key='inbox'
      open={true}
      onClose={onClose}
      anchor={anchor}
      placement='bottom-end'
      unstyled={true}
      className={styles.panel}
      testId='dm-inbox-panel'
      aria-labelledby='dm-inbox-title'
    >
      <div className={styles.header}>
        <h2 className={styles.title} id='dm-inbox-title'>
          {t('dm.inboxTitle')}
        </h2>
        <button
          type='button'
          className={styles.closeBtn}
          onClick={() => {
            focusAnchor(anchor)
            onClose()
          }}
          aria-label={t('dm.closeInbox')}
        >
          <Icon name='close' />
        </button>
      </div>

      <div className={styles.list}>
        {safeConversations.length === 0 ? (
          <p className={styles.empty}>{t('dm.noConversations')}</p>
        ) : (
          safeConversations.map((conv: DMConversationType) => (
            <button
              type='button'
              key={conv.other_player_id}
              {...testId(`dm-conversation-${conv.other_player_id}`)}
              className={styles.convRow}
              onClick={() => {
                setSelectedId(conv.other_player_id)
                setSelectedUsername(conv.other_username)
              }}
            >
              <Avatar playerId={conv.other_player_id} spec={conv.other_avatar ?? null} size='md' />
              <div className={styles.convInfo}>
                <span className={styles.convName}>{conv.other_username}</span>
                <span className={styles.convPreview}>
                  {conv.last_message_gif
                    ? t('gif.preview')
                    : conv.last_message.length > 40
                      ? `${conv.last_message.slice(0, 40)}...`
                      : conv.last_message}
                </span>
              </div>
              <div className={styles.convMeta}>
                <time className={styles.convTime}>{formatRelative(conv.last_message_at)}</time>
                {conv.unread_count > 0 && (
                  <span className={styles.unreadBadge}>{conv.unread_count}</span>
                )}
              </div>
            </button>
          ))
        )}
      </div>
    </Popover>
  )
}

function formatRelative(iso: string): string {
  const diff = Date.now() - new Date(iso).getTime()
  const mins = Math.floor(diff / 60_000)
  if (mins < 1) {
    return 'now'
  }
  if (mins < 60) {
    return `${mins}m`
  }
  const hours = Math.floor(mins / 60)
  if (hours < 24) {
    return `${hours}h`
  }
  return `${Math.floor(hours / 24)}d`
}
