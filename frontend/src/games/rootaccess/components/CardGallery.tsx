import { Card, type CardSize } from '@/ui/cards'
import { testId } from '@/utils/testId'
import { CARD_META, type CardName } from './CardDisplay'
import { CardFace } from './CardFace'
import styles from './CardGallery.module.css'

const SIZES: { size: CardSize; title: string; compact?: boolean }[] = [
  { size: 'md', title: 'Hand size' },
  { size: 'lg', title: 'Large' },
  { size: 'sm', title: 'Thumbnail', compact: true },
]

/**
 * Every Root Access card face at each size the game uses. Rendered by the
 * dev preview to review faces across themes.
 *
 * @package
 */
export function RootAccessCardGallery() {
  const cards = Object.keys(CARD_META) as CardName[]
  return (
    <div className={styles.gallery} {...testId('card-gallery')}>
      {SIZES.map(({ size, title, compact }) => (
        <section key={size} className={styles.section} aria-labelledby={`gallery-${size}`}>
          <h2 id={`gallery-${size}`} className={styles.title}>
            {title}
          </h2>
          <div className={styles.row}>
            {cards.map(card => (
              <figure key={card} className={styles.item}>
                <Card
                  size={size}
                  label={`${CARD_META[card].label} (${CARD_META[card].value})`}
                  front={
                    <div className={styles.face}>
                      <CardFace card={card} compact={compact} />
                    </div>
                  }
                />
                <figcaption className={styles.caption}>{CARD_META[card].label}</figcaption>
              </figure>
            ))}
          </div>
        </section>
      ))}
    </div>
  )
}
