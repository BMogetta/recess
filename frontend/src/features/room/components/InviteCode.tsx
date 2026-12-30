import { useTranslation } from 'react-i18next'
import { useClipboard } from '@/hooks/useClipboard'
import { useToast } from '@/ui/Toast'
import { testId } from '@/utils/testId'
import styles from '../Room.module.css'

interface InviteCodeProps {
  code: string
  isPrivate: boolean
}

export function InviteCode({ code, isPrivate }: InviteCodeProps) {
  const { t } = useTranslation()
  const { copy, copied } = useClipboard()
  const toast = useToast()

  async function handleCopy() {
    const [err] = await copy(code)
    if (err) toast.showError({ reason: 'UNKNOWN', message: err.message })
  }
  return (
    <div className={styles.shareSection}>
      {isPrivate ? (
        <>
          <p className='label'>{t('room.privateRoom')}</p>
          <p className={styles.privateNote}>{t('room.privateRoomHint')}</p>
        </>
      ) : (
        <>
          <p className='label'>{t('room.inviteCode')}</p>
          <p className={styles.privateNote}>{t('room.inviteHint')}</p>
        </>
      )}
      <div className={styles.codeBox}>
        <span {...testId('room-code-display')} className={styles.codeDisplay}>
          {code}
        </span>
        <button type='button' className='btn btn-ghost btn-sm' onClick={handleCopy}>
          {t('common.copy')}
        </button>
        <span className={styles.copiedInline} role='status'>
          {copied ? t('room.copied') : ''}
        </span>
      </div>
    </div>
  )
}
