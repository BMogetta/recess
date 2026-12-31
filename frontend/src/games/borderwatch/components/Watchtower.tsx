import type { CSSProperties } from 'react'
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
 * @package
 */
export function Watchtower({ view }: { view: PostView }) {
  const hatch = useSvgId('bw-wt-hatch')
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
      >
        <defs>
          <HatchPattern id={hatch} />
        </defs>
        {view.trench && <path className={styles.moat} d={MOAT} />}
        <path className={styles.ground} d={GROUND} />
        {flag && (
          <>
            <path className={styles.pole} d={POLE} />
            <path className={styles.flag} d={flag} data-flag={flagSide} />
          </>
        )}
        <path className={styles.tower} d={ruined ? RUIN : TOWER} data-ruin={ruined || undefined} />
        {view.blizzard && !ruined && <path className={styles.snow} d={SNOWCAPS} />}
        {!ruined && <path className={styles.gate} d={GATE} />}
        {view.control === 'self' && <path className={styles.portcullis} d={PORTCULLIS} />}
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
