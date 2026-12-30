import { CardFaceFrame } from '@/ui/cards'
import styles from './CardBack.module.css'
import { SealedScroll } from './SealedScroll'
import type { DeckName } from './types'
import { WaxSeal } from './WaxSeal'

/**
 * Card back per deck. Troops: a lozenge-diapered field with a double frame
 * and a central diamond. Orders: a sealed scroll closed with the watchtower
 * seal. The two decks differ by pattern and emblem, not by hue alone.
 * @package
 */
export function CardBack({ deck }: { deck: DeckName }) {
  if (deck === 'order') {
    return (
      <CardFaceFrame className={styles.order} data-deck='order' aria-hidden='true'>
        <SealedScroll>
          <WaxSeal className={styles.seal} mark='tower' />
        </SealedScroll>
      </CardFaceFrame>
    )
  }
  return (
    <CardFaceFrame className={styles.troop} data-deck='troop' aria-hidden='true'>
      <span className={styles.lozenge} />
    </CardFaceFrame>
  )
}
