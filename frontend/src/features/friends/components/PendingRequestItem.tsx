import { useTranslation } from 'react-i18next'
import { Avatar, type AvatarSpec } from '@/ui/avatar'
import { testId } from '@/utils/testId'
import styles from './FriendsPanel.module.css'

interface PendingRequestItemProps {
  requesterId: string
  username: string
  /** The requester's avatar, carried by the pending requests list. */
  avatar: AvatarSpec
  onAccept: (requesterId: string) => void
  onDecline: (requesterId: string) => void
  pending: boolean
}

export function PendingRequestItem({
  requesterId,
  username,
  avatar,
  onAccept,
  onDecline,
  pending,
}: PendingRequestItemProps) {
  const { t } = useTranslation()
  return (
    <div className={styles.friendRow} {...testId(`pending-${requesterId}`)}>
      <Avatar playerId={requesterId} spec={avatar} size='sm' />
      <span className={styles.friendName}>{username}</span>
      <div className={styles.friendActions}>
        <button
          type='button'
          className='btn btn-primary btn-sm'
          onClick={() => onAccept(requesterId)}
          disabled={pending}
          {...testId('accept-btn')}
        >
          {t('friends.accept')}
        </button>
        <button
          type='button'
          className='btn btn-ghost btn-sm'
          onClick={() => onDecline(requesterId)}
          disabled={pending}
          {...testId('decline-btn')}
        >
          {t('friends.decline')}
        </button>
      </div>
    </div>
  )
}
