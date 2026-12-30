import { useTranslation } from 'react-i18next'
import { Card, CardGallery, type CardGalleryEntry } from '@/ui/cards'
import { CardBack } from './CardBack'
import { CardFace, useCardName } from './CardFace'
import { ALL_CARDS } from './cardData'
import type { DeckName } from './types'

const BACKS: DeckName[] = ['troop', 'order']

/**
 * Every Borderwatch card face and both backs at every size the game uses.
 * Rendered by the dev preview and checked by the card text spec.
 *
 * @package
 */
export function BorderwatchCardGallery() {
  const { t } = useTranslation()
  const cardName = useCardName()
  const entries: CardGalleryEntry[] = [
    ...ALL_CARDS.map(card => ({
      key: card,
      caption: cardName(card),
      render: () => <Card front={<CardFace card={card} />} hoverLift={false} />,
    })),
    ...BACKS.map(deck => ({
      key: `back-${deck}`,
      caption: `Back, ${deck} deck`,
      render: () => <Card front={<CardBack deck={deck} />} hoverLift={false} />,
    })),
  ]
  return <CardGallery id='borderwatch' title={t('lobby.gameNames.borderwatch')} entries={entries} />
}
