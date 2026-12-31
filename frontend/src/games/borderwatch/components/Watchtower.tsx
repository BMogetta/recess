import { motion, type TargetAndTransition, type Transition } from 'motion/react'
import type { CSSProperties } from 'react'
import { scaleTransition, useMotionScale } from '@/hooks/useMotionPreference'
import { CAPTURE_SECONDS } from './captures'
import {
  ClaimChevrons,
  CrossedSwords,
  HatchPattern,
  Numeral,
  POST_VIEWBOX,
  postRootClass,
  TerrainBadges,
  useSvgId,
} from './postParts'
import { type PostView, postDataAttrs } from './postView'
import styles from './Watchtower.module.css'

// Shapes on the 96x64 post grid.
const TOWER = 'M36 58V20h-2v-8h5v4h6.5v-4h5v4h6.5v-4h5v8h-2v38z'
// A tower nobody has manned yet: a broken stump.
const RUIN = 'M36 58V26l3.5-3 2 3.5 3-5.5 3.5 4 3-2.5 2.5 4.5 3.5-3.5 3 3V58z'
const GATE = 'M43.5 58v-6.5a4.5 4.5 0 0 1 9 0V58z'
const PORTCULLIS = 'M46 49v9 M48 47v11 M50 49v9 M43.5 52h9 M43.5 55h9'
const GROUND = 'M20 58h56'
const MOAT = 'M24 58.5c6 5.5 42 5.5 48 0'
const POLE = 'M48 12V0.5'
// Flags fly from the pole top. The bottom player's is a swallow-tailed
// pennant, the opponent's a square banner: shape, not only hue.
const FLAGS = {
  self: 'M48 1h19l-5.5 5 5.5 5H48z',
  opp: 'M48 1h17v10H48z',
} as const
// Capture animation, in fractions of CAPTURE_SECONDS: the flag runs up the
// pole out of the keep, the portcullis drops, then the keep swells once and
// a ring spreads from it.
const RISE: Transition = { duration: 0.45 * CAPTURE_SECONDS, ease: [0.2, 0.8, 0.3, 1] }
const DROP: Transition = {
  duration: 0.25 * CAPTURE_SECONDS,
  delay: 0.35 * CAPTURE_SECONDS,
  ease: [0.5, 0, 0.75, 0],
}
const SWELL: Transition = {
  duration: 0.4 * CAPTURE_SECONDS,
  delay: 0.45 * CAPTURE_SECONDS,
  ease: 'easeInOut',
}
const RING: Transition = { duration: 0.45 * CAPTURE_SECONDS, delay: 0.5 * CAPTURE_SECONDS }
// How far below its mast-head the flag starts: inside the keep, which is
// drawn over it.
const FLAG_START = 10
const REST: TargetAndTransition = { x: 0, y: 0, scale: 1, opacity: 1 }

/**
 * Capture state of one post: `pending` while its animation waits behind
 * another post's (the flag and portcullis are hidden until its turn), or the
 * key of the capture playing now (a new key replays it).
 * @package
 */
export type PostCapture = 'pending' | number

const SNOWCAPS =
  'M33.6 12.6c.6-2.2 5.2-2.2 5.8 0z M45.1 12.6c.6-2.2 5.2-2.2 5.8 0z M56.6 12.6c.6-2.2 5.2-2.2 5.8 0z'

/**
 * The Border Post drawn as a keep on the border line. It is a ruin while
 * untouched, stands bare with crossed swords at the gate while fought over,
 * shows the claimant's flag as a dashed outline (with chevrons pointing at
 * the claimant's side) when it can be taken, and flies the holder's flag
 * once secured: the bottom player's walls solid with a pennant and the
 * portcullis down, the opponent's hatched with a square banner. Blizzard
 * adds a snowflake badge and snowcaps, Trench a ditch badge and a moat.
 * With `capture` set to a key, a secured post plays its capture: the flag
 * is raised, the portcullis closes and the keep is briefly emphasised.
 * @package
 */
export function Watchtower({ view, capture }: { view: PostView; capture?: PostCapture }) {
  const hatch = useSvgId('bw-wt-hatch')
  const motionScale = useMotionScale()
  const playing = typeof capture === 'number' && view.control !== 'contested'
  const run = (t: Transition) => scaleTransition(t, motionScale)
  // Each capture remounts the animated parts, so a new key starts over.
  const k = playing ? capture : 'rest'
  const ruined = view.control === 'contested' && !view.occupied
  // The holder's flag flies; on a claimable post, the claimant's outline.
  const flagSide = view.control !== 'contested' ? view.control : view.claim
  const flag = flagSide ? FLAGS[flagSide] : null
  return (
    <span className={styles.frame}>
      <svg
        className={`${postRootClass} ${styles.root}`}
        viewBox={POST_VIEWBOX}
        aria-hidden='true'
        style={{ '--post-hatch': `url(#${hatch})` } as CSSProperties}
        {...postDataAttrs(view)}
        data-capture={
          view.control === 'contested'
            ? undefined
            : playing
              ? 'playing'
              : capture === 'pending'
                ? 'pending'
                : undefined
        }
      >
        <defs>
          <HatchPattern id={hatch} />
        </defs>
        {view.trench && <path className={styles.moat} d={MOAT} />}
        <path className={styles.ground} d={GROUND} />
        {flag && (
          <g className={styles.mast}>
            <path className={styles.pole} d={POLE} />
            <motion.path
              key={`flag-${k}`}
              className={styles.flag}
              d={flag}
              data-flag={flagSide}
              initial={playing ? { y: FLAG_START, opacity: 0.4 } : false}
              animate={REST}
              transition={run(RISE)}
            />
          </g>
        )}
        <motion.g
          key={`keep-${k}`}
          initial={playing ? { scale: 1 } : false}
          animate={playing ? { scale: [1, 1.08, 1] } : REST}
          transition={run(SWELL)}
        >
          <path
            className={styles.tower}
            d={ruined ? RUIN : TOWER}
            data-ruin={ruined || undefined}
          />
          {view.blizzard && !ruined && <path className={styles.snow} d={SNOWCAPS} />}
          {!ruined && <path className={styles.gate} d={GATE} />}
          {view.control === 'self' && (
            <g className={styles.bars}>
              <motion.path
                className={styles.portcullis}
                d={PORTCULLIS}
                initial={playing ? { y: -6, opacity: 0 } : false}
                animate={REST}
                transition={run(DROP)}
              />
            </g>
          )}
        </motion.g>
        {playing && (
          <motion.circle
            key={`ring-${k}`}
            className={styles.ring}
            cx={48}
            cy={36}
            r={22}
            data-capture-ring={true}
            initial={{ scale: 0.7, opacity: 0 }}
            animate={{ scale: [0.7, 1.35], opacity: [0.9, 0] }}
            transition={run(RING)}
          />
        )}
        {view.control === 'contested' && view.occupied && !view.claim && (
          <g className={styles.fight}>
            <CrossedSwords x={48} y={52} s={0.6} />
          </g>
        )}
        <Numeral
          n={view.n}
          x={48}
          y={34}
          size={17}
          plate={view.control === 'opp'}
          className={styles.numeral}
        />
        {view.claim && <ClaimChevrons side={view.claim} />}
        <TerrainBadges view={view} />
      </svg>
    </span>
  )
}
