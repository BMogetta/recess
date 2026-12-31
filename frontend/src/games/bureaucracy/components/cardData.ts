import type { DossierType } from './types'

/**
 * Card art data. A dossier card is a record per type: a glyph, a stamp frame
 * shape, a ring pattern, a folder tab position and a suit hue, so every type
 * reads by glyph and shape as well as colour. One face component renders any
 * record; a new type is a new entry here and in the glyph and frame maps.
 */

/** Theme suit hue (--color-suit-{suit}). @package */
export type Tint = 'green' | 'amber' | 'teal' | 'red' | 'purple' | 'blue' | 'white' | 'grey'

/** @package */
export type Glyph =
  'calculator' | 'crane' | 'megaphone' | 'rat' | 'gavel' | 'snowflake' | 'envelope' | 'padlock'

/** Outline of the rubber stamp around the glyph. @package */
export type StampFrame =
  'circle' | 'hexagon' | 'diamond' | 'octagon' | 'square' | 'shield' | 'oval' | 'ticket'

/** Line of the stamp's inner ring. @package */
export type RingPattern = 'solid' | 'dashed' | 'dotted'

/** @package */
export interface DossierArt {
  tint: Tint
  glyph: Glyph
  frame: StampFrame
  ring: RingPattern
  /** Folder tab position: 0 left, 1 middle, 2 right. */
  tab: 0 | 1 | 2
  /** Short case code printed on the tab. */
  code: string
}

/** Art per type: glyphs, frames and codes are all distinct (a unit test checks it). @package */
export const DOSSIER_ART: Record<DossierType, DossierArt> = {
  tax_audit: {
    tint: 'green',
    glyph: 'calculator',
    frame: 'circle',
    ring: 'solid',
    tab: 0,
    code: 'TX',
  },
  zoning_citation: {
    tint: 'amber',
    glyph: 'crane',
    frame: 'hexagon',
    ring: 'dashed',
    tab: 1,
    code: 'ZN',
  },
  noise_complaint: {
    tint: 'teal',
    glyph: 'megaphone',
    frame: 'diamond',
    ring: 'dotted',
    tab: 2,
    code: 'NC',
  },
  health_violation: {
    tint: 'red',
    glyph: 'rat',
    frame: 'octagon',
    ring: 'solid',
    tab: 0,
    code: 'HV',
  },
  subpoena: { tint: 'purple', glyph: 'gavel', frame: 'square', ring: 'dashed', tab: 1, code: 'SB' },
  permit_freeze: {
    tint: 'blue',
    glyph: 'snowflake',
    frame: 'shield',
    ring: 'dotted',
    tab: 2,
    code: 'PF',
  },
  bribery_probe: {
    tint: 'white',
    glyph: 'envelope',
    frame: 'oval',
    ring: 'solid',
    tab: 0,
    code: 'BP',
  },
  asset_seizure: {
    tint: 'grey',
    glyph: 'padlock',
    frame: 'ticket',
    ring: 'dashed',
    tab: 1,
    code: 'AS',
  },
}

/** CSS value for a tint. @package */
export function tintColor(tint: Tint): string {
  return `var(--color-suit-${tint})`
}
