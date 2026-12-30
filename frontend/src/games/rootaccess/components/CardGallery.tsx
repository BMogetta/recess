import { Card, CardGallery, type CardGalleryEntry } from '@/ui/cards'
import { CARD_META, type CardName } from './CardDisplay'
import { CardFace } from './CardFace'
import styles from './CardGallery.module.css'

/**
 * Every Root Access card face, full and as the compact thumbnail (no rules
 * text), at every size the game uses. Rendered by the dev preview and
 * checked by the card text spec.
 *
 * @package
 */
export function RootAccessCardGallery() {
  const cards = Object.keys(CARD_META) as CardName[]
  const entries: CardGalleryEntry[] = [false, true].flatMap(compact =>
    cards.map(card => ({
      key: compact ? `${card}-compact` : card,
      caption: compact ? `${CARD_META[card].label} (thumbnail)` : CARD_META[card].label,
      render: () => (
        <Card
          label={`${CARD_META[card].label} (${CARD_META[card].value})`}
          hoverLift={false}
          front={
            <div className={styles.face}>
              <CardFace card={card} compact={compact} />
            </div>
          }
        />
      ),
    })),
  )
  return <CardGallery id='rootaccess' title='Root Access' entries={entries} />
}
