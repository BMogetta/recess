import type { ReactNode } from 'react'
import styles from './Crate.module.css'
import type { Tile } from './types'

/**
 * How a crate shows: `sealed` face down (a rival's crate, or one nobody has
 * opened), `relic` and `forgery` face up. @package
 */
export type CrateState = 'sealed' | Tile

/** The drawing of each state, on a 40-unit grid. Each differs by outline and glyph. */
const ART: Record<CrateState, ReactNode> = {
  // A nailed crate: two planks, a cross brace and a wax seal in the middle.
  sealed: (
    <>
      <rect className={styles.box} x='3' y='5' width='34' height='30' rx='2' />
      <path className={styles.plank} d='M3 15 H37 M3 25 H37' />
      <path className={styles.plank} d='M6 32 L34 8' />
      <circle className={styles.wax} cx='20' cy='20' r='5' />
      <path className={styles.waxMark} d='M18 20 H22 M20 18 V22' />
    </>
  ),
  // An opened crate on straw, an intact amphora standing in it.
  relic: (
    <>
      <rect className={styles.box} x='3' y='5' width='34' height='30' rx='2' />
      <path className={styles.straw} d='M6 32 L10 29 M12 33 L15 29 M26 29 L29 33 M31 29 L34 32' />
      <path
        className={styles.vessel}
        d='M17 9 H23 M18 9 C18 12 13 14 13 20 C13 26 17 30 20 30 C23 30 27 26 27 20 C27 14 22 12 22 9'
      />
      <path className={styles.mark} d='M16 20 L19 23 L24 17' />
    </>
  ),
  // A split crate: a jagged crack through a dashed frame and a broken vessel
  // crossed out.
  forgery: (
    <>
      <rect className={styles.box} x='3' y='5' width='34' height='30' rx='2' />
      <path
        className={styles.vessel}
        d='M17 9 H23 M18 9 C18 12 13 14 13 20 C13 26 17 30 20 30 C23 30 27 26 27 20 C27 14 22 12 22 9'
      />
      <path className={styles.crack} d='M21 5 L18 13 L23 18 L17 25 L21 35' />
      <path className={styles.mark} d='M15 16 L25 26 M25 16 L15 26' />
    </>
  ),
}

/** The small tag the owner sees on their own face-down crate. */
const PEEK: Record<Tile, ReactNode> = {
  relic: <circle className={styles.peekRelic} cx='33' cy='9' r='3' />,
  forgery: <path className={styles.peekForgery} d='M30 6 L36 12 M36 6 L30 12' />,
}

interface Props {
  state: CrateState
  /** On a sealed crate the owner sees: what it holds, as a corner tag. */
  peek?: Tile
  /** Just revealed: plays the turn-over flourish (not under reduced motion). */
  fresh?: boolean
}

/**
 * One crate, the game's tile. Decorative: whatever holds it names it in
 * words (the stack, the hand button, the live region).
 * @package
 */
export function Crate({ state, peek, fresh }: Props) {
  return (
    <svg
      className={styles.crate}
      data-state={state}
      data-fresh={fresh || undefined}
      viewBox='0 0 40 40'
      aria-hidden='true'
      focusable='false'
    >
      {ART[state]}
      {state === 'sealed' && peek && PEEK[peek]}
    </svg>
  )
}
