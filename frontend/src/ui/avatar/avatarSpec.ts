import { type AvatarSpec, avatarSpecSchema } from '@/lib/schema-generated.zod'

export type { AvatarSpec }
export type AvatarOptions = AvatarSpec['options']
export type AvatarOptionKey = keyof AvatarOptions

/** Value of an optional part (beard, glasses, ...) when it is absent. */
export const AVATAR_NONE = 'none'

const optionShape = avatarSpecSchema.shape.options.shape

/**
 * Allowed values per option, from shared/schemas/defs/avatar_spec.json (the
 * enums the server checks). Mostly in schema order, but integer-like colour
 * values come first (see defaultAvatarSpec), so never derive meaning from
 * the position.
 *
 * @package
 */
export const AVATAR_OPTION_VALUES = Object.fromEntries(
  Object.entries(optionShape).map(([key, schema]) => [key, schema.options as readonly string[]]),
) as { readonly [K in AvatarOptionKey]: readonly AvatarOptions[K][] }

/** @package */
export const AVATAR_OPTION_KEYS = Object.keys(optionShape) as AvatarOptionKey[]

/**
 * Chance, in percent, that a default avatar shows an optional part. Must
 * match defaultProbability in shared/avatar (Go); the shared fixture
 * shared/avatar/testdata/defaults.json keeps both in step.
 */
const DEFAULT_PROBABILITY: Partial<Record<AvatarOptionKey, number>> = {
  beard: 5,
  earrings: 10,
  freckles: 5,
  glasses: 10,
  hairAccessories: 5,
}

/** FNV-1a 32-bit over the UTF-8 bytes of s. */
function fnv1a(s: string): number {
  let h = 0x81_1c_9d_c5
  for (const byte of new TextEncoder().encode(s)) {
    h ^= byte
    h = Math.imul(h, 0x01_00_01_93) >>> 0
  }
  return h >>> 0
}

function isOptional(key: AvatarOptionKey): boolean {
  return (AVATAR_OPTION_VALUES[key] as readonly string[]).includes(AVATAR_NONE)
}

/**
 * The avatar of a player without a stored spec. Same algorithm as
 * avatar.Default in Go, so the face shown before the profile loads is the
 * one the server returns.
 */
export function defaultAvatarSpec(playerId: string): AvatarSpec {
  const options: Record<string, string> = {}
  for (const key of AVATAR_OPTION_KEYS) {
    // Sorted so the pick does not depend on enum order: zod stores enum
    // values as object keys, and integer-like ones ("724133") move first.
    const choices = AVATAR_OPTION_VALUES[key].filter(v => v !== AVATAR_NONE).sort()
    const h = fnv1a(`${playerId}:${key}`)
    if (!isOptional(key)) {
      options[key] = choices[h % choices.length]
    } else if (h % 100 < (DEFAULT_PROBABILITY[key] ?? 0)) {
      options[key] = choices[Math.floor(h / 100) % choices.length]
    } else {
      options[key] = AVATAR_NONE
    }
  }
  return { version: 1, style: 'lorelei', options: options as AvatarOptions }
}

/**
 * A random spec for the builder's Randomize button. Optional parts show up
 * about a third of the time so most results stay uncluttered.
 */
export function randomAvatarSpec(random: () => number = Math.random): AvatarSpec {
  const pick = <T>(values: readonly T[]) => values[Math.floor(random() * values.length)]
  const options: Record<string, string> = {}
  for (const key of AVATAR_OPTION_KEYS) {
    const values = AVATAR_OPTION_VALUES[key]
    const choices = values.filter(v => v !== AVATAR_NONE)
    options[key] = isOptional(key) && random() >= 1 / 3 ? AVATAR_NONE : pick(choices)
  }
  return { version: 1, style: 'lorelei', options: options as AvatarOptions }
}

/** Returns spec when it validates against the schema, otherwise null. */
export function parseAvatarSpec(spec: unknown): AvatarSpec | null {
  const parsed = avatarSpecSchema.safeParse(spec)
  return parsed.success ? parsed.data : null
}
