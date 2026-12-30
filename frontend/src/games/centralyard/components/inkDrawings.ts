import type { InkId } from './cardData'

/**
 * Ink drawings of the goods on a 48x48 grid, as data. Each stroke is a wash
 * (`fill`), an outline (`line`) or fine hatching (`hatch`); InkDrawing draws
 * them in that order with the pen colour.
 */

/** @package */
export type InkStroke = { ink: 'fill' | 'line' | 'hatch'; d: string; transform?: string }

const CAPSULE = 'M14 17h14a5.5 5.5 0 0 1 0 11H14a5.5 5.5 0 0 1 0-11z'

/** @package */
export const INK_DRAWINGS: Record<InkId, readonly InkStroke[]> = {
  tea: [
    { ink: 'fill', d: 'M12 18h20v14c0 5-3 8-8 8h-4c-5 0-8-3-8-8z' },
    { ink: 'line', d: 'M12 18h20v14c0 5-3 8-8 8h-4c-5 0-8-3-8-8z' },
    { ink: 'line', d: 'M12 18c0 2 20 2 20 0' },
    { ink: 'line', d: 'M32 22h3a4.5 4.5 0 0 1 0 9h-3' },
    { ink: 'line', d: 'M17 5c-2 3 2 5 0 9M22.5 3c-2 3 2 5 0 9M28 5c-2 3 2 5 0 9' },
    { ink: 'line', d: 'M15 26c1.6 1 1.6 3 0 4' },
    { ink: 'hatch', d: 'M26 21l5 5M24.5 23l6.5 6.5M24 26.5l7 7M24 30.5l6 6M24 34.5l3.5 3.5' },
    { ink: 'line', d: 'M8 43h28' },
  ],
  phone: [
    { ink: 'fill', d: 'M15 6h18v34H15z' },
    { ink: 'line', d: 'M18 6h12a3 3 0 0 1 3 3v28a3 3 0 0 1-3 3H18a3 3 0 0 1-3-3V9a3 3 0 0 1 3-3z' },
    {
      ink: 'line',
      d: 'M19 10h10a1 1 0 0 1 1 1v14a1 1 0 0 1-1 1H19a1 1 0 0 1-1-1V11a1 1 0 0 1 1-1z',
    },
    { ink: 'line', d: 'M29 6V2' },
    {
      ink: 'line',
      d: 'M19 30h2M23 30h2M27 30h2M19 33h2M23 33h2M27 33h2M19 36h2M23 36h2M27 36h2',
    },
    { ink: 'line', d: 'M12 20c4 1.5 20 1.5 24 0M12 23c4 1.5 20 1.5 24 0' },
    { ink: 'hatch', d: 'M19 13l4-3M19 17l8-6M20 21l9-7M24 22l5-4' },
  ],
  pills: [
    { ink: 'fill', d: CAPSULE, transform: 'rotate(-30 21 22.5)' },
    { ink: 'line', d: CAPSULE, transform: 'rotate(-30 21 22.5)' },
    { ink: 'line', d: 'M21 17v11', transform: 'rotate(-30 21 22.5)' },
    { ink: 'hatch', d: 'M23 18.5l4 8M25.5 18l4 8M28 18.5l3 6', transform: 'rotate(-30 21 22.5)' },
    { ink: 'fill', d: 'M28 35a6 6 0 1 0 12 0a6 6 0 1 0-12 0z' },
    { ink: 'line', d: 'M28 35a6 6 0 1 0 12 0a6 6 0 1 0-12 0z' },
    { ink: 'line', d: 'M30 37.5l8-5' },
    { ink: 'line', d: 'M10 37a3 3 0 1 0 6 0a3 3 0 1 0-6 0z' },
    { ink: 'line', d: 'M6 43h36' },
  ],
  shiv: [
    { ink: 'fill', d: 'M33 5l3 2.5L24 31l-4.5-2.2z' },
    { ink: 'line', d: 'M33 5l3 2.5L24 31l-4.5-2.2z' },
    { ink: 'hatch', d: 'M30.5 10.5l2 1.2M28.5 14.5l2 1.2M26.5 18.5l2 1.2M24.5 22.5l2 1.2' },
    { ink: 'fill', d: 'M19.5 28.8l4.5 2.2-6 11.5-4.5-2.3z' },
    { ink: 'line', d: 'M19.5 28.8l4.5 2.2-6 11.5-4.5-2.3z' },
    { ink: 'line', d: 'M18.2 31.5l4.5 2.2M16.9 34l4.5 2.2M15.6 36.5l4.5 2.2' },
    { ink: 'line', d: 'M8 44h28' },
  ],
  clothes: [
    {
      ink: 'fill',
      d: 'M16 8l-8 5 3 7 4-2v22h18V18l4 2 3-7-8-5c-1.5 3-4 4.5-8 4.5S17.5 11 16 8z',
    },
    {
      ink: 'line',
      d: 'M16 8l-8 5 3 7 4-2v22h18V18l4 2 3-7-8-5c-1.5 3-4 4.5-8 4.5S17.5 11 16 8z',
    },
    { ink: 'line', d: 'M27 22h5v4h-5z' },
    { ink: 'hatch', d: 'M15 30h18M15 33.5h18M15 37h18' },
    { ink: 'line', d: 'M24 12.5V40' },
  ],
  cigs: [
    { ink: 'fill', d: 'M12 18h20v24H12z' },
    { ink: 'line', d: 'M12 18h20v24H12z' },
    { ink: 'line', d: 'M12 24h20' },
    { ink: 'line', d: 'M16 18V9h4v9M22 18V6h4v12' },
    { ink: 'hatch', d: 'M16 12h4M22 9h4M16 14h4M22 11h4' },
    { ink: 'line', d: 'M33 9c-2-2 2-4 0-6M37 11c-2-2 2-4 0-6' },
    { ink: 'hatch', d: 'M15 30l14 6M15 34l10 4M19 29l10 4' },
  ],
  guard: [
    { ink: 'fill', d: 'M9 12a6 6 0 1 0 12 0a6 6 0 1 0-12 0z' },
    { ink: 'line', d: 'M9 12a6 6 0 1 0 12 0a6 6 0 1 0-12 0z' },
    { ink: 'line', d: 'M19 16l15 15M28 25l3-3M31 28l3-3' },
    { ink: 'line', d: 'M11 17L8 36M8 28H5M7.5 32H4.5' },
    { ink: 'fill', d: 'M22 34l18-4 2 9-18 4z' },
    { ink: 'line', d: 'M22 34l18-4 2 9-18 4z' },
    { ink: 'line', d: 'M29.6 36.5a2.4 2.4 0 1 0 4.8 0a2.4 2.4 0 1 0-4.8 0z' },
    { ink: 'hatch', d: 'M24 36l3-.7M37 33.5l2.5-.6M25 40l3-.7M37 37.5l2.5-.6' },
  ],
  // Chain-link fence under barbed wire: the deck back.
  fence: [
    { ink: 'line', d: 'M4 10h40' },
    { ink: 'line', d: 'M10 7l4 6M14 7l-4 6M22 7l4 6M26 7l-4 6M34 7l4 6M38 7l-4 6' },
    { ink: 'line', d: 'M6 16v28M42 16v28' },
    {
      ink: 'hatch',
      d: 'M6 20l8 8-8 8M14 20l8 8-8 8 8 8M22 20l8 8-8 8 8 8M30 20l8 8-8 8 8 8M38 20l4 4M38 36l4-4M6 20l8-4M14 20l8-4M22 20l8-4M30 20l8-4',
    },
    { ink: 'line', d: 'M4 44h40' },
  ],
}
