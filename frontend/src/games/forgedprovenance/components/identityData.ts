import { IDENTITIES, type Identity } from './types'

/** Emblem drawn for each identity (see Emblem). @package */
export type EmblemGlyph = 'book' | 'brush' | 'scales' | 'lantern' | 'key' | 'crown'

/**
 * Each dealer identity: its ink (a suit token, so every theme and colour
 * vision palette reaches it) and an emblem, so identities differ by shape
 * as well as hue. Cosmetic only.
 * @package
 */
export const IDENTITY_ART: Record<Identity, { ink: string; emblem: EmblemGlyph }> = {
  archivist: { ink: 'var(--color-suit-blue)', emblem: 'book' },
  restorer: { ink: 'var(--color-suit-green)', emblem: 'brush' },
  broker: { ink: 'var(--color-suit-amber)', emblem: 'scales' },
  smuggler: { ink: 'var(--color-suit-red)', emblem: 'lantern' },
  curator: { ink: 'var(--color-suit-purple)', emblem: 'key' },
  patron: {
    ink: 'color-mix(in oklab, var(--color-suit-red) 50%, var(--color-suit-amber))',
    emblem: 'crown',
  },
}

/** Narrows a server identity name. @package */
export function asIdentity(value: string | undefined): Identity {
  return (IDENTITIES as readonly string[]).includes(value ?? '')
    ? (value as Identity)
    : IDENTITIES[0]
}
