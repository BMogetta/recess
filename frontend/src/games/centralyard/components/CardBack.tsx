import { CardFaceFrame } from '@/ui/cards'
import styles from './CardBack.module.css'
import { InkDrawing } from './InkDrawing'
import { PaperSheet } from './PaperSheet'
import { Tape } from './SlipMount'

/**
 * Central Yard card back: a taped-up graph slip with the yard fence drawn
 * in ink inside a stamped ring.
 * @package
 */
export function CardBack() {
  return (
    <CardFaceFrame className={styles.back} aria-hidden='true'>
      <PaperSheet paper='graph'>
        <Tape />
        <span className={styles.ring} />
        <InkDrawing className={styles.fence} ink='fence' />
      </PaperSheet>
    </CardFaceFrame>
  )
}
