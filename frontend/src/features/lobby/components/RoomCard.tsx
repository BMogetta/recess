import { useTranslation } from 'react-i18next'
import type { RoomView } from '@/lib/api'
import { testId } from '@/utils/testId'
import styles from './RoomCard.module.css'

interface Props {
  view: RoomView
  onJoin: () => void
  disabled?: boolean
}

export function RoomCard({ view, onJoin, disabled }: Props) {
  const { t } = useTranslation()
  const { room, players, settings } = view
  const isPrivate = settings?.room_visibility === 'private'

  return (
    <div {...testId(`room-card-${room.id}`)} className={styles.card}>
      <div className={styles.info}>
        {isPrivate ? (
          <span
            {...testId('room-card-private-icon')}
            className={styles.codePrivate}
            title='Private room'
            role='img'
            aria-label='Private room'
          >
            🔒
          </span>
        ) : (
          <span {...testId('room-card-code')} className={styles.code}>
            {room.code}
          </span>
        )}
        <span className={styles.game}>{room.game_id}</span>
      </div>
      <div className={styles.meta}>
        <span className={styles.players}>
          <span className={styles.seats} aria-hidden='true'>
            {Array.from({ length: room.max_players }, (_, i) => (
              <span
                // biome-ignore lint/suspicious/noArrayIndexKey: seats are positional
                key={i}
                className={`${styles.seat} ${i < players.length ? styles.seatTaken : ''}`}
              />
            ))}
          </span>
          {t('lobby.roomOccupancy', { current: players.length, count: room.max_players })}
        </span>
        {!isPrivate && (
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            onClick={onJoin}
            disabled={disabled}
          >
            {t('lobby.join')} →
          </button>
        )}
      </div>
    </div>
  )
}
