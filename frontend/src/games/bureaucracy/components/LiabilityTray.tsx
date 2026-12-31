import { useTranslation } from 'react-i18next'
import { testId } from '@/utils/testId'
import styles from './LiabilityTray.module.css'
import { countByType } from './logic'
import { TrayToken, trayLevel } from './TrayToken'
import { DOSSIER_TYPES, type Dossier } from './types'

interface Props {
  cards: readonly Dossier[]
  /** Whose tray, as the accessible name says it ("your", "Ana's"). */
  owner: string
  tid?: string
}

/**
 * A Liability Tray: one stack per dossier type taken, in deck order. The
 * stacks are decorative; the row carries one accessible name that lists
 * every type and count and says which are one away from a sanction.
 * @package
 */
export function LiabilityTray({ cards, owner, tid }: Props) {
  const { t } = useTranslation()
  const counts = countByType(cards)
  const present = DOSSIER_TYPES.filter(type => counts[type] > 0)
  const parts = present.map(type => {
    const part = t('bureaucracy.trayPart', {
      count: counts[type],
      type: t(`bureaucracy.types.${type}`),
    })
    return trayLevel(counts[type]) === 'warning' ? `${part} (${t('bureaucracy.oneAway')})` : part
  })
  const label = present.length
    ? t('bureaucracy.trayOf', { owner, list: parts.join(', ') })
    : t('bureaucracy.trayEmpty', { owner })
  return (
    <span className={styles.tray} role='img' aria-label={label} {...(tid ? testId(tid) : {})}>
      {present.length === 0 ? (
        <span className={styles.empty} aria-hidden='true' />
      ) : (
        present.map(type => <TrayToken key={type} type={type} count={counts[type]} />)
      )}
    </span>
  )
}
