import type { CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { CardFaceFrame, FitText } from '@/ui/cards'
import { testId } from '@/utils/testId'
import styles from './CardFace.module.css'
import { type CardRecord, cardRecord, suitColor } from './cardData'
import { InkDrawing } from './InkDrawing'
import { PaperSheet } from './PaperSheet'
import { HangTag, Tape } from './SlipMount'
import { Stamp } from './Stamp'
import { TallyMarks } from './TallyMarks'
import { type CardName, cardKey } from './types'

/** Stamp wording per sale rule. */
function useStampText() {
  const { t } = useTranslation()
  return (record: CardRecord) => {
    switch (record.rule) {
      case 'basic':
        return { main: t('centralyard.basic'), sub: t('centralyard.minSale', { n: 1 }) }
      case 'expensive':
        return {
          main: t('centralyard.minSale', { n: record.minSale }),
          sub: t('centralyard.expensive'),
        }
      case 'favor':
        return { main: t('centralyard.favorShort'), sub: t('centralyard.offTheBooks') }
    }
  }
}

interface Props {
  card: CardName
  selected?: boolean
  /** Test id, unique per zone and position (for example cy-market-2). */
  tid?: string
}

/**
 * Face of a Central Yard card: a kraft slip taped up (goods) or hung as a
 * tag (favors), with tally marks for the deck count, a pen drawing of the
 * good, its name typed on and a rubber stamp with the sale rule. Content
 * keeps to the start edge where it can, since a fanned hand covers the end
 * side. The name is the face's accessible text.
 *
 * @package
 */
export function CardFace({ card, selected = false, tid }: Props) {
  const { t } = useTranslation()
  const stampText = useStampText()
  const record = cardRecord(card)
  const stamp = stampText(record)
  return (
    <CardFaceFrame
      className={styles.face}
      style={{ '--cy-acc': suitColor(record.suit) } as CSSProperties}
      data-card={cardKey(card)}
      data-rule={record.rule}
      selected={selected}
      {...(tid ? testId(tid) : {})}
    >
      <PaperSheet paper={record.paper} torn={record.mount === 'tape'}>
        {record.mount === 'tape' ? <Tape /> : <HangTag />}
        <TallyMarks className={styles.tally} count={record.copies} />
        <FitText className={styles.count} aria-hidden='true'>
          {t('centralyard.inDeck', { n: record.copies })}
        </FitText>
        <InkDrawing className={styles.ink} ink={record.ink} />
        <FitText className={styles.name}>{t(`centralyard.cards.${cardKey(card)}`)}</FitText>
        <Stamp className={styles.stamp} kind={record.stamp} main={stamp.main} sub={stamp.sub} />
      </PaperSheet>
    </CardFaceFrame>
  )
}

/** Plain-text name of a card, for labels and announcements. @package */
export function useCardName() {
  const { t } = useTranslation()
  return (card: string) => t(`centralyard.cards.${cardKey(card)}`)
}
