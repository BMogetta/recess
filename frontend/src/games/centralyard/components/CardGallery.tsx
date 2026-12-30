import { useTranslation } from 'react-i18next'
import { Card, CardGallery, type CardGalleryEntry } from '@/ui/cards'
import { CardBack } from './CardBack'
import { CardFace, useCardName } from './CardFace'
import { ALL_CARDS } from './cardData'

/**
 * Every Central Yard card face and the back at every size the game uses.
 * Rendered by the dev preview and checked by the card text spec.
 *
 * @package
 */
export function CentralYardCardGallery() {
  const { t } = useTranslation()
  const cardName = useCardName()
  const entries: CardGalleryEntry[] = [
    ...ALL_CARDS.map(card => ({
      key: card,
      caption: cardName(card),
      render: () => <Card front={<CardFace card={card} />} hoverLift={false} />,
    })),
    {
      key: 'back',
      caption: 'Back',
      render: () => <Card front={<CardBack />} hoverLift={false} />,
    },
  ]
  return <CardGallery id='centralyard' title={t('lobby.gameNames.centralyard')} entries={entries} />
}
