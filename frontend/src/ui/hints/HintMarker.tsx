import styles from './Hints.module.css'

/** What a hint points out; each kind has its own glyph. */
export type HintKind = 'legal' | 'win' | 'block'

const GLYPHS: Record<HintKind, string> = { legal: '✓', win: '★', block: '!' }

/**
 * Corner badge on a hinted move. It pairs with `hintTargetClass` (a dashed
 * outline), so a hint never relies on colour alone. Decorative: the hinted
 * element's accessible name carries the same fact. Needs a positioned parent.
 */
export function HintMarker({ kind = 'legal' }: { kind?: HintKind }) {
  return (
    <span className={styles.hintMarker} data-kind={kind} aria-hidden='true'>
      {GLYPHS[kind]}
    </span>
  )
}

/** Dashed outline for a hinted move; pair it with a `HintMarker`. */
export const hintTargetClass = styles.hintTarget
