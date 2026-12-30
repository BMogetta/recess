import { useTranslation } from 'react-i18next'
import { useClipboard } from '@/hooks/useClipboard'
import { useToast } from '@/ui/Toast'
import { testId } from '@/utils/testId'
import styles from '../Room.module.css'

interface Props {
  gameName: string
  /** "2-4 players", once the game's limits are known. */
  playerRange: string | null
  code: string
  isPrivate: boolean
  isCooperative: boolean
  isSpectator: boolean
}

/** The room's identity band: which game, how to join, and its state. */
export function RoomHeader({
  gameName,
  playerRange,
  code,
  isPrivate,
  isCooperative,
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
            {isSpectator && <span className='badge badge-muted'>{t('room.spectating')}</span>}
          </div>
        </div>
      </div>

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
    </header>
  )
}

const CopyIcon = (
  <svg
    aria-hidden='true'
    width='16'
    height='16'
    viewBox='0 0 24 24'
    fill='none'
    stroke='currentColor'
    strokeWidth='1.6'
  >
    <rect x='9' y='9' width='12' height='12' rx='2' />
    <path d='M5 15H4a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v1' />
  </svg>
)

const CheckIcon = (
  <svg
    aria-hidden='true'
    width='16'
    height='16'
    viewBox='0 0 24 24'
    fill='none'
    stroke='currentColor'
    strokeWidth='2'
    strokeLinecap='round'
  >
    <path d='M5 12.5l4.5 4.5L19 7.5' />
  </svg>
)
