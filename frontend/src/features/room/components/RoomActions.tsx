import { useTranslation } from 'react-i18next'
import { ErrorMessage } from '@/ui/ErrorMessage'
import type { AppError } from '@/utils/errors'
import { testId } from '@/utils/testId'
import styles from '../Room.module.css'

interface RoomActionsProps {
  isSpectator: boolean
  isOwner: boolean
  /** A solo room starts with its one seat. */
  isSolo?: boolean
  canStart: boolean
  starting: boolean
  startError: AppError | null
  playersNeeded: number
  onStart: () => void
  onLeave: () => void
}

export function RoomActions({
  isSpectator,
  isOwner,
  isSolo = false,
  canStart,
  starting,
  startError,
  playersNeeded,
  onStart,
  onLeave,
}: RoomActionsProps) {
  const { t } = useTranslation()
  const leave = (
    <button
      type='button'
      className='btn btn-danger'
      onClick={onLeave}
      {...testId('leave-room-btn')}
    >
      {t('room.leaveRoom')}
    </button>
  )
  return (
    <div className={styles.actionBar}>
      {/* Everything sits on the right: the bottom-left corner belongs to the
          floating Friends button. */}
      <div className={styles.actions}>
        {isSpectator ? (
          <>
            <p className={styles.waitingHost}>{t('room.spectatingHint')}</p>
            {leave}
          </>
        ) : isOwner ? (
          <>
            {leave}
            <button
              type='button'
              {...testId('start-game-btn')}
              data-can-start={canStart}
              className={`btn btn-primary ${styles.startBtn}`}
              onClick={onStart}
              disabled={!canStart || starting}
            >
              {starting
                ? t('room.starting')
                : canStart
                  ? isSolo
                    ? t('room.startSolo')
                    : t('room.startGame')
                  : t('room.needMorePlayers', { count: playersNeeded })}
            </button>
          </>
        ) : (
          <>
            <p className={styles.waitingHost}>{t('room.waitingForHost')}</p>
            {leave}
          </>
        )}
      </div>
      <ErrorMessage error={startError} />
    </div>
  )
}
