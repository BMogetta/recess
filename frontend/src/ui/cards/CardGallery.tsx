import type { CSSProperties, ReactNode } from 'react'
import { testId } from '@/utils/testId'
import styles from './CardGallery.module.css'

/** One card (face or back) in a gallery. */
export interface CardGalleryEntry {
  key: string
  caption: string
  /** Renders the card at a width in CSS pixels. The gallery also sets the
   * kit's --card-w-sm/md/lg to that width, so a kit Card of any size fits. */
  render: (width: number) => ReactNode
}

export interface CardGallerySize {
  width: number
  title: string
}

/**
 * Card widths the games use, smallest to largest. The fluid layouts clamp
 * their card widths between these values (GameViewport and GameTable hands
 * at every hand card size preference, a hand card grown on hover or focus,
 * Borderwatch posts, pile and opponent thumbnails, lobby previews), so a
 * face that fits at each of them fits in the app.
 */
export const CARD_GALLERY_SIZES: readonly CardGallerySize[] = [
  { width: 26, title: 'Smallest table thumbnail, 26px' },
  { width: 36, title: 'Table thumbnail, 36px' },
  { width: 48, title: 'Smallest hand card, 48px' },
  { width: 60, title: 'Pile and small card, 60px' },
  { width: 76, title: 'Board post, 76px' },
  { width: 88, title: 'Phone hand, 88px' },
  { width: 112, title: 'Hand card, 112px' },
  { width: 132, title: 'Large card, 132px' },
  { width: 200, title: 'Lobby preview and enlarged card, 200px' },
]

interface Props {
  /** Game id, for the test id (card-gallery-{id}). */
  id: string
  title: string
  entries: readonly CardGalleryEntry[]
  sizes?: readonly CardGallerySize[]
}

/**
 * Every card of a game at every size it is shown in. The dev preview renders
 * one per game to review faces across themes, and the card text check
 * (tests/fit/card-text.spec.ts) runs over it.
 */
export function CardGallery({ id, title, entries, sizes = CARD_GALLERY_SIZES }: Props) {
  return (
    <section
      className={styles.gallery}
      aria-labelledby={`card-gallery-${id}-title`}
      {...testId(`card-gallery-${id}`)}
    >
      <h2 id={`card-gallery-${id}-title`} className={styles.title}>
        {title}
      </h2>
      {sizes.map(size => (
        <div key={size.width} className={styles.size}>
          <h3 className={styles.sizeTitle}>{size.title}</h3>
          <div
            className={styles.row}
            style={
              {
                '--card-w-sm': `${size.width}px`,
                '--card-w-md': `${size.width}px`,
                '--card-w-lg': `${size.width}px`,
              } as CSSProperties
            }
          >
            {entries.map(entry => (
              <figure
                key={entry.key}
                className={styles.item}
                data-gallery-card={entry.key}
                data-gallery-width={size.width}
              >
                {entry.render(size.width)}
                <figcaption className={styles.caption}>{entry.caption}</figcaption>
              </figure>
            ))}
          </div>
        </div>
      ))}
    </section>
  )
}
