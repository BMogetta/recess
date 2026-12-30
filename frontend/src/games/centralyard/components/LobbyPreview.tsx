import type { CSSProperties } from 'react'
import { Card } from '@/ui/cards'
import { CardFace } from './CardFace'
import styles from './LobbyPreview.module.css'
import type { CardName } from './types'

const MARKET: CardName[] = ['GOOD_TEA', 'GOOD_PHONE', 'UTIL_GUARD']

/** Top of the phone token stack, top first. */
const TOKENS = [5, 5, 3]

/**
 * Lobby showcase vignette: a market laid out on the yard's concrete, with a
 * stack of goods tokens waiting for a sale. Decorative; the lobby names the
 * game next to it.
 * @package
 */
export function CentralYardLobbyPreview({ variant = 'hero' }: { variant?: 'hero' | 'thumb' }) {
  const market: CardName[] = variant === 'hero' ? MARKET : ['GOOD_PHONE']
  return (
    <div className={styles.root} data-variant={variant} aria-hidden='true'>
      <div className={styles.market}>
        {market.map((card, i) => (
          <div key={card} className={styles.slot} style={{ '--i': i } as CSSProperties}>
            <Card front={<CardFace card={card} />} hoverLift={false} />
          </div>
        ))}
      </div>
      <div className={styles.stack}>
        {/* Bottom of the stack first, so the top token paints over the rest. */}
        {(variant === 'hero' ? TOKENS : TOKENS.slice(0, 1))
          .map((value, depth) => ({ value, depth }))
          .reverse()
          .map(({ value, depth }) => (
            <span
              key={depth}
              className={styles.token}
              data-top={depth === 0 || undefined}
              style={{ '--i': depth } as CSSProperties}
            >
              {value}
            </span>
          ))}
      </div>
    </div>
  )
}
