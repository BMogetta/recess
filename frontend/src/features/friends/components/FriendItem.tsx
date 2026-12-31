import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Avatar, type AvatarSpec } from '@/ui/avatar'
import { ConfirmDialog } from '@/ui/confirm'
import { Icon } from '@/ui/icons'
import { Menu, MenuItem } from '@/ui/popover'
import { testId } from '@/utils/testId'
import styles from './FriendsPanel.module.css'

interface FriendItemProps {
  friendId: string
  username: string
  /** The friend's avatar, carried by the friends list. */
  avatar: AvatarSpec
  online: boolean
  onDM: (friendId: string) => void
  onRemove: (friendId: string) => void
  onBlock: (friendId: string, username: string, avatar: AvatarSpec) => void
  /** Runs when the avatar or name link opens the profile (closes the panel). */
  onOpenProfile?: () => void
  removePending: boolean
  blockPending: boolean
}

type Confirming = 'remove' | 'block' | null

/**
 * One row of the friends list. Messaging is the visible action; remove and
 * block sit in the options menu and each asks for confirmation first.
 */
export function FriendItem({
  friendId,
  username,
  avatar,
  online,
  onDM,
  onRemove,
  onBlock,
  onOpenProfile,
  removePending,
  blockPending,
}: FriendItemProps) {
  const { t } = useTranslation()
  const [confirming, setConfirming] = useState<Confirming>(null)

  return (
    <div
      className={styles.friendRow}
      aria-busy={removePending || undefined}
      {...testId(`friend-${friendId}`)}
    >
      <span
        className={styles.presenceDot}
        data-online={String(online)}
        role='img'
        aria-label={online ? t('friends.online') : t('friends.offline')}
      />
      <Link
        to='/profile/$playerId'
        params={{ playerId: friendId }}
        className={styles.friendLink}
        title={t('friends.viewProfile', { username })}
        onClick={e => {
          // A modified or middle click opens a new tab: keep the panel.
          if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
          onOpenProfile?.()
        }}
        {...testId('friend-profile-link')}
      >
        <Avatar playerId={friendId} spec={avatar} size='sm' />
        <span className={styles.friendName}>{username}</span>
      </Link>
      <div className={styles.friendActions}>
        <button
          type='button'
          className={styles.iconBtn}
          onClick={() => onDM(friendId)}
          aria-label={t('friends.message', { username })}
          title={t('friends.message', { username })}
          {...testId('dm-btn')}
        >
          <Icon name='message' />
        </button>
        <Menu
          trigger={<Icon name='more' />}
          label={t('friends.options', { username })}
          triggerClassName={styles.iconBtn}
          testId='friend-menu'
        >
          <MenuItem
            onClick={() => setConfirming('remove')}
            disabled={removePending}
            testId='remove-btn'
          >
            <Icon name='trash' />
            {t('friends.removeFriend')}
          </MenuItem>
          <MenuItem
            danger={true}
            onClick={() => setConfirming('block')}
            disabled={blockPending}
            testId='block-btn'
          >
            <Icon name='block' />
            {t('profile.block')}
          </MenuItem>
        </Menu>
      </div>

      {confirming === 'remove' && (
        <ConfirmDialog
          title={t('friends.removeTitle', { username })}
          message={<p>{t('friends.removeBody', { username })}</p>}
          confirmLabel={t('friends.removeFriend')}
          onConfirm={() => {
            setConfirming(null)
            onRemove(friendId)
          }}
          onCancel={() => setConfirming(null)}
          testId='remove-friend-dialog'
        />
      )}
      {confirming === 'block' && (
        <ConfirmDialog
          title={t('friends.blockTitle', { username })}
          message={<p>{t('friends.blockBody', { username })}</p>}
          confirmLabel={t('profile.block')}
          onConfirm={() => {
            setConfirming(null)
            onBlock(friendId, username, avatar)
          }}
          onCancel={() => setConfirming(null)}
          testId='block-friend-dialog'
        />
      )}
    </div>
  )
}
