import { useTranslation } from 'react-i18next'
import { useClipboard } from '@/hooks/useClipboard'
import { Icon } from '@/ui/icons'
import { useToast } from '@/ui/Toast'
import { testId } from '@/utils/testId'
import styles from '../Room.module.css'

interface Props {
  gameName: string
  /** "2-4 players", once the game's limits are known. */
  playerRange: string | null
  /** Join code; empty for a private room the viewer is not a member of. */
  code: string
  isPrivate: boolean
  isCooperative: boolean
  /** A solo room: nobody can join it, so it shows no room code. */
  isSolo?: boolean
  isSpectator: boolean
}

/** The room's identity band: which game, how to join, and its state. */
export function RoomHeader({
  gameName,
  playerRange,
  code,
  isPrivate,
  isCooperative,
  isSolo = false,
  isSpectator,
}: Props) {
  const { t } = useTranslation()
  const toast = useToast()
  const { copy, copied } = useClipboard()

  async function handleCopy() {
    const [err] = await copy(code)
    if (err) toast.showError({ reason: 'UNKNOWN', message: err.message })
  }

  return (
    <header className={styles.header}>
      <div className={styles.identity}>
        {/* A seal with the game's initial stands in for game art. */}
        <span className={styles.seal} aria-hidden='true'>
          {gameName.charAt(0)}
        </span>
        <div className={styles.titleBlock}>
          <h1 className={styles.gameName} {...testId('room-game')}>
            {gameName}
          </h1>
          <div className={styles.metaRow}>
            {playerRange && <span className={styles.gamePlayers}>{playerRange}</span>}
            <span className='badge badge-amber'>{t('room.waiting')}</span>
            <span className='badge badge-muted' {...testId('room-visibility')}>
              {isPrivate ? t('room.privateBadge') : t('room.publicBadge')}
            </span>
            {isCooperative && <span className='badge badge-muted'>{t('room.cooperative')}</span>}
            {isSolo && (
              <span className='badge badge-muted' {...testId('room-solo-badge')}>
                {t('room.soloBadge')}
              </span>
            )}
            {isSpectator && <span className='badge badge-muted'>{t('room.spectating')}</span>}
          </div>
        </div>
      </div>

      {/* The server sends a private room's code only to its members. */}
      {!isSolo && code && (
        <div className={styles.codeBlock}>
          <span className={styles.codeLabel}>{t('room.roomCode')}</span>
          <div className={styles.codeRow}>
            <p {...testId('room-code')} className={styles.code}>
              {code}
            </p>
            <button
              type='button'
              className={styles.iconBtn}
              onClick={handleCopy}
              aria-label={t('room.copyCode')}
              title={t('room.copyCode')}
              data-copied={copied || undefined}
              {...testId('room-code-copy')}
            >
              {copied ? CheckIcon : CopyIcon}
            </button>
            {/* Announces the copy for screen readers; empty otherwise. */}
            <span className={styles.copiedNote} role='status'>
              {copied ? t('room.copied') : ''}
            </span>
          </div>
        </div>
      )}
    </header>
  )
}

const CopyIcon = <Icon name='copy' />

const CheckIcon = <Icon name='check' />
