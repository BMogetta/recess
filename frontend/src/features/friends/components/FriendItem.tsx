import { Avatar, type AvatarSpec } from '@/ui/avatar'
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
  removePending: boolean
  blockPending: boolean
}

export function FriendItem({
  friendId,
  username,
  avatar,
  online,
  onDM,
  onRemove,
  onBlock,
  removePending,
  blockPending,
}: FriendItemProps) {
  return (
    <div className={styles.friendRow} {...testId(`friend-${friendId}`)}>
      <span
        className={styles.presenceDot}
        data-online={String(online)}
        role='img'
        aria-label={online ? 'Online' : 'Offline'}
      />
      <Avatar playerId={friendId} spec={avatar} size='sm' />
      <span className={styles.friendName}>{username}</span>
      <div className={styles.friendActions}>
        <button
          type='button'
          className={styles.actionBtn}
          onClick={() => onDM(friendId)}
          title='Send DM'
          {...testId('dm-btn')}
        >
          DM
        </button>
        <button
          type='button'
          className={styles.actionBtn}
          onClick={() => onRemove(friendId)}
          disabled={removePending}
          title='Remove friend'
          aria-label='Remove friend'
          {...testId('remove-btn')}
        >
          {removePending ? '...' : 'x'}
        </button>
        <button
          type='button'
          className={`${styles.actionBtn} ${styles.actionBtnDanger}`}
          onClick={() => onBlock(friendId, username, avatar)}
          disabled={blockPending}
          title='Block player'
          {...testId('block-btn')}
        >
          {blockPending ? '...' : 'Block'}
        </button>
      </div>
    </div>
  )
}
