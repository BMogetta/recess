import { useTranslation } from 'react-i18next'
import { CardFaceFrame, FitText } from '@/ui/cards'
import { testId } from '@/utils/testId'
import { cardRecord } from './cardData'
import { OrderFace } from './OrderFace'
import { TroopFace } from './TroopFace'
import { factionKey, orderKey, parseTroop } from './types'

/** Plain-text name of a card ("Crimson 5", "Ambush"), for labels. @package */
export function useCardName() {
  const { t } = useTranslation()
  return (card: string) => {
    const troop = parseTroop(card)
    if (troop) {
      return t('borderwatch.troopName', {
        faction: t(`borderwatch.factions.${factionKey(troop.faction)}`),
        value: troop.value,
      })
    }
    return t(`borderwatch.orders.${orderKey(card)}`)
  }
}

interface Props {
  card: string
  selected?: boolean
  /** Test id, unique per zone and position (for example bw-hand-2). */
  tid?: string
}

/**
 * Full card face, used everywhere a card shows: hand, post sides, discard,
 * previews. Resolves the card's art record and renders the troop or order
 * face; an unknown id gets a plain face with its raw id.
 *
 * @package
 */
export function CardFace({ card, selected = false, tid }: Props) {
  const record = cardRecord(card)
  const testIdProps = tid ? testId(tid) : undefined
  if (record?.type === 'troop') {
    return <TroopFace record={record} selected={selected} testIdProps={testIdProps} />
  }
  if (record?.type === 'order') {
    return <OrderFace record={record} selected={selected} testIdProps={testIdProps} />
  }
  return (
    <CardFaceFrame selected={selected} {...testIdProps}>
      <FitText>{card}</FitText>
    </CardFaceFrame>
  )
}
