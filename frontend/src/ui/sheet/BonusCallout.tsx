import { AnimatePresence, motion } from 'motion/react'
import {
  scaleTransition,
  useMotionScale,
  useReducedMotionPreference,
} from '@/hooks/useMotionPreference'
import { testId } from '@/utils/testId'
import styles from './Sheet.module.css'

export interface Bonus {
  /** Changes for every new bonus so the same text can celebrate twice. */
  id: string
  title: string
  detail?: string
}

/**
 * A short celebration when a region or track completes. The text is always
 * announced through a live region; the flourish is decoration only.
 */
export function BonusCallout({ bonus }: { bonus: Bonus | null }) {
  const reduced = useReducedMotionPreference()
  const motionScale = useMotionScale()
  return (
    <div className={styles.bonusHost}>
      <div className={styles.srOnly} aria-live='polite' {...testId('bonus-announcement')}>
        {bonus ? `${bonus.title}${bonus.detail ? `. ${bonus.detail}` : ''}` : ''}
      </div>
      <AnimatePresence>
        {bonus && (
          <motion.div
            key={bonus.id}
            className={styles.bonus}
            aria-hidden='true'
            initial={reduced ? { opacity: 0 } : { opacity: 0, y: 10, scale: 0.92 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, y: -6 }}
            transition={
              reduced
                ? { duration: 0.15 }
                : scaleTransition({ type: 'spring', stiffness: 380, damping: 22 }, motionScale)
            }
          >
            <span className={styles.bonusBurst} />
            <span className={styles.bonusStar}>★</span>
            <span className={styles.bonusText}>
              <strong>{bonus.title}</strong>
              {bonus.detail && <span>{bonus.detail}</span>}
            </span>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}
