import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { GetQueueCooldownResponse } from '@/lib/schema-generated.zod'
import { testId } from '@/utils/testId'
import styles from './NewGamePanel.module.css'

/** Formats seconds as m:ss, or h:mm:ss from one hour up. */
export function formatCooldown(totalSecs: number): string {
  const secs = Math.max(0, Math.ceil(totalSecs))
  const h = Math.floor(secs / 3600)
  const m = Math.floor((secs % 3600) / 60)
  const s = (secs % 60).toString().padStart(2, '0')
  return h > 0 ? `${h}:${m.toString().padStart(2, '0')}:${s}` : `${m}:${s}`
}

interface Props {
  reason: NonNullable<GetQueueCooldownResponse['reason']>
  /** Epoch ms when the cooldown ends. */
  endsAt: number
  /** Called once when the countdown reaches zero. */
  onExpired: () => void
}

/**
 * Remaining ranked queue cooldown. Render it inside a live region that stays
 * mounted, so the reason is announced when it appears; the countdown is a
 * timer, which screen readers do not announce on every tick.
 */
export function QueueCooldown({ reason, endsAt, onExpired }: Props) {
  const { t } = useTranslation()
  const [now, setNow] = useState(() => Date.now())
  const left = Math.max(0, (endsAt - now) / 1000)
  const expired = left <= 0

  useEffect(() => {
    if (expired) {
      onExpired()
      return
    }
    const id = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(id)
  }, [expired, onExpired])

  return (
    <div {...testId('queue-cooldown')} className={styles.cooldown}>
      <p className={styles.cooldownReason}>
        {reason === 'no_show' ? t('lobby.cooldownNoShow') : t('lobby.cooldownDeclines')}
      </p>
      <p className={styles.cooldownTimer} role='timer' {...testId('queue-cooldown-remaining')}>
        {t('lobby.cooldownRemaining', { time: formatCooldown(left) })}
      </p>
    </div>
  )
}
