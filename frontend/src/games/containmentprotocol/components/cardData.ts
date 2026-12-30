import { colorLetter } from './logic'
import type { CableColor } from './types'

/**
 * Card art data. A module card is a record (system, value); each system maps
 * to a placard shape, a warning band pattern and a suit hue, so the system
 * reads by shape and pattern as well as colour. One face component renders
 * any record; a new system is a new entry here and in the shape and band
 * maps, never a new face.
 */

/** Theme suit hue (--color-suit-{suit}), or the theme accent. @package */
export type Tint = 'red' | 'blue' | 'green' | 'amber' | 'white' | 'accent' | 'unknown'

/** @package */
export type PlacardShape =
  'diamond' | 'circle' | 'hexagon' | 'triangle' | 'square' | 'octagon' | 'sealed'

/** @package */
export type BandPattern =
  'hazard' | 'ruler' | 'chevron' | 'dots' | 'checker' | 'spectrum' | 'redacted'

/** @package */
export interface SystemArt {
  tint: Tint
  shape: PlacardShape
  band: BandPattern
}

/** Art per system: shapes and bands are all distinct (a unit test checks it). @package */
export const SYSTEM_ART: Record<CableColor, SystemArt> = {
  RED: { tint: 'red', shape: 'diamond', band: 'hazard' },
  BLUE: { tint: 'blue', shape: 'circle', band: 'ruler' },
  GREEN: { tint: 'green', shape: 'hexagon', band: 'chevron' },
  YELLOW: { tint: 'amber', shape: 'triangle', band: 'dots' },
  WHITE: { tint: 'white', shape: 'square', band: 'checker' },
  MULTI: { tint: 'accent', shape: 'octagon', band: 'spectrum' },
}

/** Art of a card the viewer cannot see. @package */
export const SEALED_ART: SystemArt = { tint: 'unknown', shape: 'sealed', band: 'redacted' }

/** Copies of each value per system: 3/2/2/2/1 (mirrors the engine). @package */
export const COPIES_PER_VALUE: Readonly<Record<number, number>> = { 1: 3, 2: 2, 3: 2, 4: 2, 5: 1 }

/** Cards per system. @package */
export const SYSTEM_SIZE = 10

/** @package */
export interface ModuleRecord {
  color: CableColor
  value: number
  letter: string
  copies: number
  art: SystemArt
}

/** Art record of a face-up card. @package */
export function moduleRecord(color: CableColor, value: number): ModuleRecord {
  return {
    color,
    value,
    letter: colorLetter(color),
    copies: COPIES_PER_VALUE[value] ?? 0,
    art: SYSTEM_ART[color],
  }
}

/** CSS value for a tint. @package */
export function tintColor(tint: Tint): string {
  switch (tint) {
    case 'accent':
      return 'var(--color-interactive)'
    case 'unknown':
      return 'var(--color-text-secondary)'
    default:
      return `var(--color-suit-${tint})`
  }
}
