import type { ReactNode } from 'react'
import type { Glyph } from './cardData'
import styles from './DossierGlyph.module.css'

/** Line drawings on a 24 unit grid, in currentColor. */
const GLYPHS: Record<Glyph, ReactNode> = {
  calculator: (
    <>
      <rect x='5' y='2.5' width='14' height='19' rx='2' />
      <rect x='7.5' y='5' width='9' height='4' rx='0.5' />
      <g className={styles.dots}>
        <circle cx='8.5' cy='12.5' r='1' />
        <circle cx='12' cy='12.5' r='1' />
        <circle cx='15.5' cy='12.5' r='1' />
        <circle cx='8.5' cy='16.5' r='1' />
        <circle cx='12' cy='16.5' r='1' />
        <circle cx='15.5' cy='16.5' r='1' />
      </g>
    </>
  ),
  crane: (
    <>
      <path d='M7 21V4M3.5 6.5H20.5M7 4l5 2.5M7 9l4-2.5M16.5 6.5V12' />
      <path d='M16.5 12a1.8 1.8 0 1 1-1.8 1.8' />
      <rect x='3.5' y='6.5' width='2.5' height='2.5' />
      <path d='M3.5 21h7' />
    </>
  ),
  megaphone: (
    <>
      <path d='M4 10v4h3l8 4V6l-8 4z' />
      <path d='M7.5 14l1.5 5h2l-1-4.5' />
      <path d='M17.5 9.5q1.5 2.5 0 5M19.5 7.5q3 4.5 0 9' />
    </>
  ),
  rat: (
    <>
      <path d='M3.5 16c0-4.5 4.5-6.5 8.5-6 3 .4 4.8 1.8 6.8 2l2.2 1-2 1c-2 1-4 3-7 3z' />
      <circle cx='15.5' cy='10.5' r='1.6' />
      <circle className={styles.fill} cx='18.4' cy='12.7' r='0.6' />
      <path d='M3.5 16c-2 1-1.6 4 1.8 3.4M8 17v2.2M12.5 17v2.2' />
    </>
  ),
  gavel: (
    <>
      <rect x='9.5' y='2.8' width='9' height='5' rx='1' transform='rotate(45 14 5.3)' />
      <path d='M11.6 10.4L4 18' />
      <rect x='11' y='18.5' width='10' height='3' rx='1' />
    </>
  ),
  snowflake: (
    <>
      <path d='M12 2.5v19M3.8 7.25l16.4 9.5M3.8 16.75l16.4-9.5' />
      <path d='M9.6 4.2L12 6.4l2.4-2.2M9.6 19.8L12 17.6l2.4 2.2' />
      <path d='M4.4 10.4l3.1-1 -.7-3.1M19.6 13.6l-3.1 1 .7 3.1' />
      <path d='M4.4 13.6l3.1 1-.7 3.1M19.6 10.4l-3.1-1 .7-3.1' />
    </>
  ),
  envelope: (
    <>
      <path d='M6.5 8V3.5h11V8' />
      <circle cx='12' cy='6' r='1.2' />
      <rect x='3' y='8' width='18' height='12.5' rx='1.5' />
      <path d='M3 9l9 6 9-6' />
    </>
  ),
  padlock: (
    <>
      <path d='M8 11V7.5a4 4 0 0 1 8 0V11' />
      <rect x='5' y='11' width='14' height='10' rx='2' />
      <circle cx='12' cy='15.2' r='1.3' />
      <path d='M12 16.5v2' />
    </>
  ),
}

/**
 * The line drawing of a dossier type, in currentColor. Decorative: whatever
 * shows it names the type in words.
 * @package
 */
export function DossierGlyph({ glyph, className }: { glyph: Glyph; className?: string }) {
  return (
    <svg
      className={className ? `${styles.glyph} ${className}` : styles.glyph}
      viewBox='0 0 24 24'
      aria-hidden='true'
      focusable='false'
      data-glyph={glyph}
    >
      {GLYPHS[glyph]}
    </svg>
  )
}
