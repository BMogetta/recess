import type { CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { CardFaceFrame, CardSrOnly, FitText } from '@/ui/cards'
import { suitColor, type TroopRecord } from './cardData'
import { CHARGES } from './heraldry'
import { Pennant } from './Pennant'
import { Ribbon } from './Ribbon'
import { Shield } from './Shield'
import styles from './TroopFace.module.css'

interface Props {
  record: TroopRecord
  selected?: boolean
  /** Test id props for the face root. */
  testIdProps?: Record<string, string>
}

/**
 * Heraldic troop card: pennant with the value, the faction's arms on a
 * shield, the faction name on a ribbon and the unit type below. Screen
 * readers get the plain card name; the printed parts are decorative.
 * @package
 */
export function TroopFace({ record, selected = false, testIdProps }: Props) {
  const { t } = useTranslation()
  const faction = t(`borderwatch.factions.${record.key}`)
  return (
    <CardFaceFrame
      className={styles.face}
      style={{ '--bw-acc': suitColor(record.arms.suit) } as CSSProperties}
      data-faction={record.key}
      selected={selected}
      {...testIdProps}
    >
      <CardSrOnly>{t('borderwatch.troopName', { faction, value: record.value })}</CardSrOnly>
      <Pennant
        value={String(record.value)}
        badge={CHARGES[record.arms.charge]}
        badgeViewBox='8 8 44 50'
      />
      <FitText className={styles.kind} aria-hidden='true'>
        {t('borderwatch.kinds.troop')}
      </FitText>
      <Shield
        className={styles.shield}
        division={record.arms.division}
        charge={record.arms.charge}
      />
      <Ribbon className={styles.ribbon}>{faction}</Ribbon>
      <FitText className={styles.unit} aria-hidden='true'>
        {t(`borderwatch.units.${record.key}`)}
      </FitText>
      <span className={styles.ornaments} aria-hidden='true' />
    </CardFaceFrame>
  )
}
