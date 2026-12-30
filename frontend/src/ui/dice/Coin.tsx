import { motion, type TargetAndTransition } from 'motion/react'
import { useMemo } from 'react'
import { useReducedMotionPreference } from '@/hooks/useMotionPreference'
import { testId } from '@/utils/testId'
import styles from './Dice.module.css'
import type { CoinFace, CoinProps } from './types'
import { LAND_MS, useRoll } from './useRoll'

const LABEL: Record<CoinFace, string> = { heads: 'heads', tails: 'tails' }

function HeadsMark() {
  return (
    <svg viewBox='0 0 40 40' className={styles.coinMark} aria-hidden='true'>
      <circle cx='20' cy='20' r='15' className={styles.coinRing} />
      <path d='M20 9l3 7.5 8 .5-6.2 5 2 7.8L20 25.5l-6.8 4.3 2-7.8-6.2-5 8-.5z' />
    </svg>
  )
}

function TailsMark() {
  return (
    <svg viewBox='0 0 40 40' className={styles.coinMark} aria-hidden='true'>
      <circle cx='20' cy='20' r='15' className={styles.coinRing} />
      <path d='M25 9.5a11 11 0 1 0 0 21a8.5 8.5 0 0 1 0-21z' />
    </svg>
  )
}

/** A coin that flips and lands on the side it is given. */
export function Coin({
  result,
  rollKey,
  onSettled,
  size = 'md',
  announce = true,
  delayMs = 0,
  tossScale = 1,
}: CoinProps) {
  const reduced = useReducedMotionPreference()
  const { phase, settledValue, rollId } = useRoll({
    value: result,
    rollKey,
    reduced,
    delayMs,
    onSettled,
  })
  const final = phase === 'settled' ? (settledValue ?? result) : result
  const restY = final === 'tails' ? 180 : 0
  // biome-ignore lint/correctness/useExhaustiveDependencies: new spin count per roll
  const turns = useMemo(() => 4 + Math.floor(Math.random() * 3), [rollId])
  const delay = delayMs / 1000

  let flip: TargetAndTransition = { rotateY: restY, y: 0, transition: { duration: 0 } }
  let shadow: TargetAndTransition = { scale: 1, opacity: 1 }
  if (phase === 'tumbling') {
    flip = {
      rotateY: [0, 360],
      y: [0, -20, 0],
      transition: { duration: 0.45, repeat: Infinity, ease: 'linear' },
    }
    shadow = { scale: [1, 0.6, 1], transition: { duration: 0.45, repeat: Infinity } }
  } else if (phase === 'landing') {
    flip = {
      rotateY: [0, turns * 360 + restY],
      y: [0, -130 * tossScale, 0, -14 * tossScale, 0],
      transition: {
        duration: LAND_MS / 1000,
        delay,
        rotateY: { duration: (LAND_MS / 1000) * 0.62, delay, ease: [0.2, 0.6, 0.35, 1] },
        y: { duration: LAND_MS / 1000, delay, times: [0, 0.32, 0.62, 0.8, 1], ease: 'easeOut' },
      },
    }
    shadow = {
      scale: [1, 0.35, 1, 0.85, 1],
      opacity: [1, 0.3, 1, 0.8, 1],
      transition: { duration: LAND_MS / 1000, delay, times: [0, 0.32, 0.62, 0.8, 1] },
    }
  } else if (phase === 'fade') {
    flip = { rotateY: restY, opacity: [0, 1], transition: { duration: 0.18 } }
  }

  const label =
    phase === 'settled' && settledValue ? `Coin showing ${LABEL[settledValue]}` : 'Coin, flipping'

  return (
    <span
      className={styles.coin}
      data-size={size}
      data-phase={phase}
      data-value={phase === 'settled' ? (settledValue ?? '') : ''}
      role='img'
      aria-label={label}
      {...testId('coin')}
    >
      <motion.span key={`shadow-${rollId}`} className={styles.shadow} animate={shadow} />
      <motion.span
        key={`coin-${rollId}`}
        className={styles.coinBody}
        initial={false}
        animate={flip}
      >
        <span className={styles.coinFace} data-coin-face='heads'>
          <HeadsMark />
        </span>
        <span className={`${styles.coinFace} ${styles.coinBack}`} data-coin-face='tails'>
          <TailsMark />
        </span>
      </motion.span>
      <span className={styles.srOnly} data-face=''>
        {phase === 'settled' && settledValue ? settledValue : ''}
      </span>
      {announce && (
        <span className={styles.srOnly} aria-live='polite'>
          {phase === 'settled' && settledValue && rollId > 0 ? `Coin: ${LABEL[settledValue]}` : ''}
        </span>
      )}
    </span>
  )
}
