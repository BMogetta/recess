import type { ReactNode } from 'react'
import styles from './Emblem.module.css'
import type { EmblemGlyph } from './identityData'

/** The strokes of each emblem, on a 24-unit grid. */
const GLYPHS: Record<EmblemGlyph, ReactNode> = {
  // An open ledger.
  book: (
    <>
      <path d='M3 6 L12 8 L21 6 L21 18 L12 20 L3 18 Z' />
      <path d='M12 8 L12 20' />
    </>
  ),
  // A restorer's brush.
  brush: (
    <>
      <path d='M5 19 L14 10' />
      <path d='M14 10 L18 5 L20 7 L15 12 Z' />
      <path d='M5 19 L3 21' />
    </>
  ),
  // A broker's balance.
  scales: (
    <>
      <path d='M12 4 L12 20 M7 20 L17 20 M4 8 L20 8' />
      <path d='M4 8 L2 14 L7 14 Z M20 8 L17 14 L22 14 Z' />
    </>
  ),
  // A shuttered lantern.
  lantern: (
    <>
      <path d='M9 4 L15 4 M12 2 L12 4' />
      <path d='M8 6 L16 6 L17 19 L7 19 Z' />
      <path d='M10 10 L14 10 L14 15 L10 15 Z' />
    </>
  ),
  // A vault key.
  key: (
    <>
      <circle cx='7' cy='12' r='4' />
      <path d='M11 12 L21 12 M18 12 L18 16 M21 12 L21 15' />
    </>
  ),
  // A patron's coronet.
  crown: (
    <>
      <path d='M3 18 L3 8 L8 13 L12 5 L16 13 L21 8 L21 18 Z' />
      <path d='M3 21 L21 21' />
    </>
  ),
}

/**
 * A dealer identity's emblem, drawn in the current colour. Decorative:
 * the seat names the identity in words.
 * @package
 */
export function Emblem({ glyph }: { glyph: EmblemGlyph }) {
  return (
    <svg className={styles.emblem} viewBox='0 0 24 24' aria-hidden='true' focusable='false'>
      {GLYPHS[glyph]}
    </svg>
  )
}
