import { useTranslation } from 'react-i18next'
import { CardFaceFrame, FitText } from '@/ui/cards'
import type { OrderRecord } from './cardData'
import { SEAL_MARKS } from './heraldry'
import styles from './OrderFace.module.css'
import { Pennant } from './Pennant'
import { SealedScroll } from './SealedScroll'
import { WaxSeal } from './WaxSeal'

interface Props {
  record: OrderRecord
  selected?: boolean
  testIdProps?: Record<string, string>
}

/**
 * Order card as a sealed scroll: kind header, wax seal with the order's mark,
 * the name, its effect and a footer. Wild orders also hang a pennant with
 * the values they stand for. The name is the face's accessible text.
 * @package
 */
export function OrderFace({ record, selected = false, testIdProps }: Props) {
  const { t } = useTranslation()
  return (
    <CardFaceFrame
      className={styles.face}
      data-order={record.kind}
      data-wild={record.wild || undefined}
      selected={selected}
      {...testIdProps}
    >
      <SealedScroll>
        {record.wild && (
          <Pennant
            value={t(`borderwatch.wildValue.${record.key}`)}
            badge={SEAL_MARKS[record.mark]}
            badgeViewBox='0 0 24 24'
          />
        )}
        <span className={styles.header} aria-hidden='true'>
          <FitText className={styles.kind}>{t(`borderwatch.kinds.${record.kind}`)}</FitText>
        </span>
        <WaxSeal className={styles.seal} mark={record.mark} />
        <FitText className={styles.name}>{t(`borderwatch.orders.${record.key}`)}</FitText>
        <FitText className={styles.effect} aria-hidden='true'>
          {t(`borderwatch.orderShort.${record.key}`)}
        </FitText>
        <FitText className={styles.foot} aria-hidden='true'>
          {t('borderwatch.sealedOrder')}
        </FitText>
      </SealedScroll>
    </CardFaceFrame>
  )
}
