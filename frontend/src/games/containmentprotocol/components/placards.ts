import type { PlacardShape } from './cardData'

/**
 * Placard outlines on a 60x60 grid, as data: an outer path, an inner
 * keyline and where the system letter and the value sit inside the shape.
 */

/** @package */
export interface PlacardGeometry {
  outer: string
  inner: string
  letterY: number
  valueY: number
}

function polygon(sides: number, r: number, rotation: number, cx = 30, cy = 30): string {
  const pts: string[] = []
  for (let i = 0; i < sides; i++) {
    const a = rotation + (2 * Math.PI * i) / sides
    pts.push(`${(cx + r * Math.cos(a)).toFixed(2)} ${(cy + r * Math.sin(a)).toFixed(2)}`)
  }
  return `M${pts.join('L')}z`
}

function circle(r: number, cx = 30, cy = 30): string {
  return `M${cx - r} ${cy}a${r} ${r} 0 1 0 ${2 * r} 0a${r} ${r} 0 1 0-${2 * r} 0z`
}

function rounded(x: number, size: number, r: number): string {
  const s = size - 2 * r
  return `M${x + r} ${x}h${s}a${r} ${r} 0 0 1 ${r} ${r}v${s}a${r} ${r} 0 0 1-${r} ${r}h-${s}a${r} ${r} 0 0 1-${r}-${r}v-${s}a${r} ${r} 0 0 1 ${r}-${r}z`
}

/** @package */
export const PLACARDS: Record<PlacardShape, PlacardGeometry> = {
  diamond: {
    outer: 'M30 2L58 30 30 58 2 30z',
    inner: 'M30 8L52 30 30 52 8 30z',
    letterY: 19,
    valueY: 40,
  },
  circle: { outer: circle(27), inner: circle(22), letterY: 19, valueY: 40 },
  hexagon: { outer: polygon(6, 28, 0), inner: polygon(6, 23, 0), letterY: 19, valueY: 40 },
  triangle: { outer: 'M30 3L58 55H2z', inner: 'M30 11L51 51H9z', letterY: 27, valueY: 49 },
  square: { outer: rounded(5, 50, 5), inner: rounded(10, 40, 3), letterY: 19, valueY: 41 },
  octagon: {
    outer: polygon(8, 28, Math.PI / 8),
    inner: polygon(8, 23, Math.PI / 8),
    letterY: 19,
    valueY: 40,
  },
  sealed: { outer: rounded(5, 50, 5), inner: rounded(10, 40, 3), letterY: 19, valueY: 41 },
}
