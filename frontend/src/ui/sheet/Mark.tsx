import { AnimatePresence, motion } from 'motion/react'
import { useMotionScale, useReducedMotionPreference } from '@/hooks/useMotionPreference'
import styles from './Sheet.module.css'

export type MarkShape = 'check' | 'cross' | 'circle' | 'digit' | 'star' | 'tally'

interface MarkProps {
  shape: MarkShape | null
  /** Written value for digits. */
  value?: number | string
  /** Pending marks use the lighter pending ink. */
  pending?: boolean
  /** Seed for the small hand-made wobble, stable per cell. */
  seed?: string
}

function wobble(seed: string, i: number, amount = 3): number {
  let h = 2_166_136_261
  const s = `${seed}:${i}`
  for (let k = 0; k < s.length; k++) {
    h ^= s.charCodeAt(k)
    h = Math.imul(h, 16_777_619)
  }
  return (((h >>> 0) % 1000) / 1000 - 0.5) * 2 * amount
}

function strokes(shape: MarkShape, seed: string): string[] {
  const w = (i: number, a?: number) => wobble(seed, i, a).toFixed(1)
  switch (shape) {
    case 'check':
      return [
        `M${22 + +w(1)} ${54 + +w(2)} Q38 ${66 + +w(3)} 42 ${73 + +w(4)} Q55 ${46 + +w(5)} ${80 + +w(6)} ${26 + +w(7)}`,
      ]
    case 'cross':
      return [
        `M${24 + +w(1)} ${24 + +w(2)} Q50 ${48 + +w(3)} ${77 + +w(4)} ${78 + +w(5)}`,
        `M${77 + +w(6)} ${23 + +w(7)} Q50 ${52 + +w(8)} ${23 + +w(9)} ${77 + +w(10)}`,
      ]
    case 'circle':
      return [
        `M${50 + +w(1)} ${18 + +w(2)} C${86 + +w(3)} ${18} ${88} ${80 + +w(4)} ${50} ${82} C${14} ${84 + +w(5)} ${12 + +w(6)} ${20} ${56 + +w(7)} ${21 + +w(8)}`,
      ]
    case 'star':
      return ['M50 16 L59 40 L84 41 L64 56 L71 81 L50 66 L29 81 L36 56 L16 41 L41 40 Z']
    case 'tally':
      return [
        `M${30 + +w(1)} ${22} L${34 + +w(2)} ${78}`,
        `M${52 + +w(3)} ${22} L${56 + +w(4)} ${78}`,
      ]
    default:
      return []
  }
}

/** A hand-drawn pen mark. Draws in when it appears and rubs out when removed. */
export function Mark({ shape, value, pending = false, seed = '' }: MarkProps) {
  const reduced = useReducedMotionPreference()
  const motionScale = useMotionScale()
  const draw = reduced
    ? { duration: 0 }
    : { duration: 0.32 * motionScale, ease: [0.4, 0, 0.2, 1] as const }
  return (
    <AnimatePresence>
      {shape && (
        <motion.svg
          key={`${shape}-${value ?? ''}`}
          className={styles.mark}
          data-pending={pending || undefined}
          data-mark={shape}
          viewBox='0 0 100 100'
          aria-hidden='true'
          exit={
            reduced
              ? { opacity: 0, transition: { duration: 0 } }
              : { opacity: 0, transition: { duration: 0.2 * motionScale } }
          }
        >
          {shape === 'digit' ? (
            <motion.text
              x='50'
              y='54'
              textAnchor='middle'
              dominantBaseline='middle'
              fontSize='56'
              className={styles.markDigit}
              style={{ transformBox: 'fill-box', transformOrigin: 'center' }}
              initial={reduced ? false : { opacity: 0, scale: 0.6, rotate: -8 }}
              animate={{ opacity: 1, scale: 1, rotate: 0 }}
              transition={draw}
            >
              {value}
            </motion.text>
          ) : (
            strokes(shape, seed).map((d, i) => (
              <motion.path
                // biome-ignore lint/suspicious/noArrayIndexKey: strokes are a fixed sequence per shape
                key={i}
                d={d}
                className={shape === 'star' ? styles.markStar : styles.markStroke}
                initial={reduced ? false : { pathLength: 0 }}
                animate={{ pathLength: 1 }}
                exit={reduced ? undefined : { pathLength: 0 }}
                transition={{ ...draw, delay: reduced ? 0 : i * 0.16 * motionScale }}
              />
            ))
          )}
        </motion.svg>
      )}
    </AnimatePresence>
  )
}
