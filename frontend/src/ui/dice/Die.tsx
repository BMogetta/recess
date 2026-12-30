import { motion, type TargetAndTransition, type Transition } from 'motion/react'
import { useMemo } from 'react'
import { useReducedMotionPreference } from '@/hooks/useMotionPreference'
import { testId } from '@/utils/testId'
import styles from './Dice.module.css'
import type { DieProps, DieSides } from './types'
import { LAND_MS, useRoll, useTumbleFace } from './useRoll'

// ---------------------------------------------------------------------------
// Polyhedra drawn in a 100x100 box: the silhouette, the facet edges around
// the face toward the viewer, and that face, where the number sits.
// ---------------------------------------------------------------------------

interface Shape {
  silhouette: string
  face: string
  edges: string
  /** Where the numeral sits (centre of the front face) and its size. */
  label: { x: number; y: number; size: number }
}

function regular(n: number, r: number, rotateDeg: number, cx = 50, cy = 50): [number, number][] {
  return Array.from({ length: n }, (_, i) => {
    const a = ((rotateDeg + (360 / n) * i) * Math.PI) / 180
    return [cx + r * Math.cos(a), cy + r * Math.sin(a)]
  })
}

const pts = (p: [number, number][]) =>
  p.map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(' ')

type Pt = [number, number]

function lines(pairs: [Pt, Pt][]): string {
  return pairs
    .map(
      ([[x1, y1], [x2, y2]]) =>
        `M${x1.toFixed(1)} ${y1.toFixed(1)}L${x2.toFixed(1)} ${y2.toFixed(1)}`,
    )
    .join('')
}

const decagon = regular(10, 47, -90)
const pentagon = regular(5, 24, -90)
const hexagon = regular(6, 47, -90)
const d20Face = regular(3, 27, -90, 50, 54)

const SHAPES: Record<Exclude<DieSides, 6>, Shape> = {
  // Tetrahedron seen from above one face: three faces meet at the apex.
  4: {
    silhouette: '50,6 95,88 5,88',
    face: '50,6 95,88 50,62',
    edges: 'M50 6L50 62M50 62L95 88M50 62L5 88',
    label: { x: 50, y: 80, size: 22 },
  },
  // Octahedron: a square on its point, with the front face as the upper triangle.
  8: {
    silhouette: '50,4 94,50 50,96 6,50',
    face: '50,4 82,62 18,62',
    edges: 'M18 62L50 96L82 62M6 50L18 62M94 50L82 62',
    label: { x: 50, y: 48, size: 24 },
  },
  // Pentagonal trapezohedron: a kite face between its neighbours.
  10: {
    silhouette: '50,3 93,42 50,97 7,42',
    face: '50,14 76,47 50,74 24,47',
    edges: 'M50 3L50 14M93 42L76 47M7 42L24 47M50 74L50 97',
    label: { x: 50, y: 49, size: 22 },
  },
  // Dodecahedron: a pentagon ringed by five more.
  12: {
    silhouette: pts(decagon),
    face: pts(pentagon),
    edges: lines(pentagon.map((p, i) => [p, decagon[i * 2]] as [Pt, Pt])),
    label: { x: 50, y: 53, size: 24 },
  },
  // Icosahedron: a triangle in a hexagonal outline.
  20: {
    silhouette: pts(hexagon),
    face: pts(d20Face),
    edges: lines([
      [d20Face[0], hexagon[0]],
      [d20Face[0], hexagon[1]],
      [d20Face[0], hexagon[5]],
      [d20Face[1], hexagon[1]],
      [d20Face[1], hexagon[2]],
      [d20Face[1], hexagon[3]],
      [d20Face[2], hexagon[3]],
      [d20Face[2], hexagon[4]],
      [d20Face[2], hexagon[5]],
    ]),
    label: { x: 50, y: 61, size: 21 },
  },
}

// d6 pips on a 3x3 grid (cells 0..8).
const PIPS: Record<number, number[]> = {
  1: [4],
  2: [0, 8],
  3: [0, 4, 8],
  4: [0, 2, 6, 8],
  5: [0, 2, 4, 6, 8],
  6: [0, 2, 3, 5, 6, 8],
}

// Cube rotation that brings a face to the front.
const CUBE_FRONT: Record<number, { rotateX: number; rotateY: number }> = {
  1: { rotateX: 0, rotateY: 0 },
  2: { rotateX: 0, rotateY: -90 },
  3: { rotateX: -90, rotateY: 0 },
  4: { rotateX: 90, rotateY: 0 },
  5: { rotateX: 0, rotateY: 90 },
  6: { rotateX: 0, rotateY: -180 },
}

const CUBE_FACES = [1, 2, 3, 4, 5, 6] as const

const toss: Transition = { duration: LAND_MS / 1000, ease: [0.22, 0.9, 0.3, 1] }

/** 6 and 9 (and their kin) are underlined so they read the same from any side. */
function needsUnderline(n: number, sides: DieSides) {
  return sides >= 8 && (n === 6 || n === 9)
}

function Pips({ value }: { value: number }) {
  return (
    <span className={styles.pips} aria-hidden='true'>
      {Array.from({ length: 9 }, (_, cell) => (
        <span
          // biome-ignore lint/suspicious/noArrayIndexKey: pip cells are positional
          key={cell}
          className={PIPS[value]?.includes(cell) ? styles.pip : styles.pipEmpty}
        />
      ))}
    </span>
  )
}

/**
 * A die that lands on the value it is given. The tumble is decoration; the
 * outcome always comes from props. A null value tumbles until it arrives.
 */
export function Die({
  sides,
  value,
  rollKey,
  onSettled,
  size = 'md',
  announce = true,
  delayMs = 0,
  tossScale = 1,
}: DieProps) {
  const reduced = useReducedMotionPreference()
  const { phase, settledValue, rollId } = useRoll({ value, rollKey, reduced, delayMs, onSettled })
  const moving = phase === 'tumbling' || phase === 'landing'
  const flicker = useTumbleFace(moving, sides)
  const shown =
    phase === 'settled' ? (settledValue ?? value ?? 1) : phase === 'fade' ? (value ?? 1) : flicker
  const name = `d${sides}`
  const label =
    phase === 'settled' && settledValue !== null
      ? `${name} showing ${settledValue}`
      : `${name}, rolling`

  // Per-roll randomness for the path only (where it is thrown from and how it spins).
  // biome-ignore lint/correctness/useExhaustiveDependencies: new path per roll
  const path = useMemo(() => {
    const side = Math.random() < 0.5 ? -1 : 1
    return { side, spin: 2 + Math.floor(Math.random() * 2) }
  }, [rollId])

  const delay = delayMs / 1000
  let body: TargetAndTransition = { x: 0, y: 0, rotate: 0, opacity: 1 }
  let shadow: TargetAndTransition = { scale: 1, opacity: 1 }
  if (phase === 'tumbling') {
    body = {
      y: [0, -16, 0],
      rotate: [0, 180 * path.side, 360 * path.side],
      transition: { duration: 0.55, repeat: Infinity, ease: 'easeInOut' },
    }
    shadow = {
      scale: [1, 0.7, 1],
      opacity: [1, 0.6, 1],
      transition: { duration: 0.55, repeat: Infinity },
    }
  } else if (phase === 'landing') {
    body = {
      x: [70 * path.side * tossScale, 18 * path.side * tossScale, -4 * path.side, 0],
      y: [-120 * tossScale, 0, -28 * tossScale, 0, -7 * tossScale, 0],
      rotate: [path.side * 360 * path.spin, path.side * 90, path.side * -8, 0],
      transition: { ...toss, delay, y: { ...toss, delay, times: [0, 0.35, 0.55, 0.72, 0.86, 1] } },
    }
    shadow = {
      scale: [0.4, 1, 0.75, 1, 0.92, 1],
      opacity: [0.2, 1, 0.6, 1, 0.85, 1],
      transition: { ...toss, delay, times: [0, 0.35, 0.55, 0.72, 0.86, 1] },
    }
  } else if (phase === 'fade') {
    body = { opacity: [0, 1], transition: { duration: 0.18 } }
  }

  return (
    <span
      className={styles.die}
      data-size={size}
      data-sides={sides}
      data-phase={phase}
      data-value={phase === 'settled' ? (settledValue ?? '') : ''}
      role='img'
      aria-label={label}
      {...testId(`die-d${sides}`)}
    >
      <motion.span key={`shadow-${rollId}`} className={styles.shadow} animate={shadow} />
      <motion.span key={`body-${rollId}`} className={styles.body} initial={false} animate={body}>
        {sides === 6 ? (
          <Cube
            value={shown}
            phase={phase}
            rollId={rollId}
            delay={delay}
            spin={path.spin}
            side={path.side}
          />
        ) : (
          <Poly sides={sides} value={shown} phase={phase} side={path.side} delay={delay} />
        )}
      </motion.span>
      {announce && (
        <span className={styles.srOnly} aria-live='polite'>
          {phase === 'settled' && settledValue !== null && rollId > 0
            ? `${name} rolled ${settledValue}`
            : ''}
        </span>
      )}
    </span>
  )
}

function Poly({
  sides,
  value,
  phase,
  side,
  delay,
}: {
  sides: Exclude<DieSides, 6>
  value: number
  phase: string
  side: number
  delay: number
}) {
  const shape = SHAPES[sides]
  // Flips about the vertical axis sell the 3D tumble of a flat drawing.
  const flip: TargetAndTransition =
    phase === 'landing'
      ? {
          rotateY: [side * 540, side * 180, 0],
          rotateX: [40, -10, 0],
          transition: { ...toss, delay },
        }
      : phase === 'tumbling'
        ? {
            rotateY: [0, 360 * side],
            transition: { duration: 0.7, repeat: Infinity, ease: 'linear' },
          }
        : { rotateY: 0, rotateX: 0 }
  return (
    <motion.svg className={styles.poly} viewBox='0 0 100 100' initial={false} animate={flip}>
      <polygon className={styles.polySilhouette} points={shape.silhouette} />
      <path className={styles.polyEdges} d={shape.edges} />
      <polygon className={styles.polyFace} points={shape.face} />
      <text
        className={styles.numeral}
        x={shape.label.x}
        y={shape.label.y}
        fontSize={shape.label.size}
        textAnchor='middle'
        dominantBaseline='middle'
        textDecoration={needsUnderline(value, sides) ? 'underline' : undefined}
        data-face=''
      >
        {value}
      </text>
    </motion.svg>
  )
}

function Cube({
  value,
  phase,
  rollId,
  delay,
  spin,
  side,
}: {
  value: number
  phase: string
  rollId: number
  delay: number
  spin: number
  side: number
}) {
  const target = CUBE_FRONT[value] ?? CUBE_FRONT[1]
  let pose: TargetAndTransition = { ...target, transition: { duration: 0 } }
  if (phase === 'tumbling') {
    pose = {
      rotateX: [0, 360],
      rotateY: [0, 360 * side],
      transition: { duration: 0.8, repeat: Infinity, ease: 'linear' },
    }
  } else if (phase === 'landing') {
    pose = {
      rotateX: [target.rotateX + 360 * spin, target.rotateX + 20, target.rotateX],
      rotateY: [target.rotateY + 360 * spin * side, target.rotateY - 12 * side, target.rotateY],
      transition: { ...toss, delay },
    }
  }
  return (
    <span className={styles.cubeStage}>
      <motion.span key={`cube-${rollId}`} className={styles.cube} initial={false} animate={pose}>
        {CUBE_FACES.map(face => (
          <span key={face} className={styles.cubeFace} data-cube-face={face}>
            <Pips value={face} />
          </span>
        ))}
      </motion.span>
      {/* Text copy of the front face for tests and text-based tools. */}
      <span className={styles.srOnly} data-face=''>
        {value}
      </span>
    </span>
  )
}
