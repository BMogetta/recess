import type { ChargeId, DivisionId, SealMarkId } from './cardData'

/**
 * Heraldry glyphs as data, keyed by id. Shield art lives on a 60x70 grid,
 * seal marks on a 24x24 grid. A glyph has filled parts (`fill`, drawn in
 * the text colour with a card-face halo), stroked parts (`line`, drawn as a
 * halo stroke under an ink stroke) or both, repeated once per transform.
 */

/** @package */
export interface Glyph {
  fill?: string
  line?: string
  /** SVG transforms; the glyph is drawn once per entry (none: once). */
  repeat?: readonly string[]
}

/** Heater shield outline on the 60x70 grid. @package */
export const SHIELD_PATH = 'M4 4h52v26c0 20-12 30-26 36C16 60 4 50 4 30z'

/** Accent part of each field division, clipped to the shield. @package */
export const DIVISIONS: Record<DivisionId, string> = {
  // Per bend: the lower-left half below a diagonal.
  bend: 'M4 4L56 66H4z',
  // A chevron band across the middle.
  chevron: 'M4 48L30 24 56 48V60L30 36 4 60z',
  // Per pale: the right half.
  pale: 'M30 0h30v70H30z',
  // A fess: a horizontal band.
  fess: 'M0 23h60v16H0z',
  // A saltire: two crossed diagonal bars.
  saltire: 'M0 0h9l51 60v10h-9L0 10z M60 0h-9L0 60v10h9L60 10z',
  // Quarterly: top-left and bottom-right quarters.
  quarterly: 'M0 0h30v32H0z M30 32h30v38H30z',
}

function star(cx: number, cy: number, outer: number, inner: number, points: number): string {
  const parts: string[] = []
  for (let i = 0; i < points * 2; i++) {
    const r = i % 2 === 0 ? outer : inner
    const a = -Math.PI / 2 + (i * Math.PI) / points
    parts.push(`${(cx + r * Math.cos(a)).toFixed(2)} ${(cy + r * Math.sin(a)).toFixed(2)}`)
  }
  return `M${parts.join('L')}z`
}

/** Faction charges, centred on the shield (60x70 grid). @package */
export const CHARGES: Record<ChargeId, Glyph> = {
  sword: {
    fill: 'M28.2 13L30 9l1.8 4v28h-3.6z M22 41h16v3.4H22z M28.4 44.4h3.2v7h-3.2z M27.6 54a2.4 2.4 0 1 0 4.8 0a2.4 2.4 0 1 0-4.8 0z',
  },
  bow: { line: 'M21 12c17 7 17 33 0 40M21 12v40M14 32h30M39 28l5 4-5 4' },
  pine: { fill: 'M30 11l9 12h-4.5l7.5 10h-5l7 10H16l7-10h-5l7.5-10H21z M27.5 43h5v9h-5z' },
  horseshoe: {
    fill: 'M18 14h7v16a5 5 0 0 0 10 0V14h7v16a12 12 0 0 1-24 0z M16 12h11v3H16z M33 12h11v3H33z',
  },
  star: { fill: star(30, 32, 15, 6.5, 5) },
  hammer: { fill: 'M17 14h26v10H17z M27.5 24h5v28h-5z' },
}

const DAGGER =
  'M12 1l1.6 2.5v10.5h-3.2V3.5z M8 14h8v1.75H8z M11 15.75h2v4h-2z M10.7 21a1.3 1.3 0 1 0 2.6 0a1.3 1.3 0 1 0-2.6 0z'

/** Order seal marks (24x24 grid), pressed into the wax. @package */
export const SEAL_MARKS: Record<SealMarkId, Glyph> = {
  // Watchtower: the order deck back, never an order.
  tower: { line: 'M7 21V9h10v12z M7 9V5h2v2h2V5h2v2h2V5h2v4 M10.5 21v-4a1.5 1.5 0 0 1 3 0v4' },
  crown: { line: 'M4 17l2-9 4 4 2-6 2 6 4-4 2 9z M4 20h16' },
  banner: { line: 'M6 21V3 M6 4h12l-3 4 3 4H6' },
  buckler: { line: 'M12 4l7 2.5v5c0 4.5-3 7.5-7 9-4-1.5-7-4.5-7-9v-5z M12 8v9 M8.5 12h7' },
  snowflake: {
    line: 'M12 3v18M4.2 7.5l15.6 9M4.2 16.5l15.6-9 M10 4.5l2 2 2-2M10 19.5l2-2 2 2',
  },
  trench: { line: 'M3 9h4v6h10V9h4 M3 19c2-1.5 4-1.5 6 0s4 1.5 6 0 4-1.5 6 0' },
  eye: {
    line: 'M2 12c3-5 7-7 10-7s7 2 10 7c-3 5-7 7-10 7s-7-2-10-7z M9 12a3 3 0 1 0 6 0a3 3 0 1 0-6 0',
  },
  arrows: { line: 'M4 8h14l-3-3M20 16H6l3 3' },
  daggers: { fill: DAGGER, repeat: ['rotate(40 12 12)', 'rotate(-40 12 12)'] },
  door: { line: 'M4 4h8v16H4z M9 12h11M17 9l3 3-3 3' },
}
