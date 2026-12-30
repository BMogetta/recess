import { createAvatar } from '@dicebear/core'
import * as lorelei from '@dicebear/lorelei'
import { AVATAR_NONE, type AvatarOptions, type AvatarSpec } from './avatarSpec'

type LoreleiOptions = Parameters<typeof createAvatar<typeof lorelei>>[1]

type OptionalPart = 'beard' | 'earrings' | 'freckles' | 'glasses' | 'hairAccessories'

/**
 * Turns a stored spec into DiceBear options. Every value comes from the
 * spec's schema enums (checked by the server and by `parseAvatarSpec`), and
 * each part is pinned to a single value, so the seed plays no role.
 *
 * @package
 */
export function toLoreleiOptions(o: AvatarOptions): LoreleiOptions {
  const optional = (part: OptionalPart) =>
    o[part] === AVATAR_NONE
      ? { [`${part}Probability`]: 0 }
      : { [part]: [o[part]], [`${part}Probability`]: 100 }

  return {
    seed: 'recess',
    radius: 50,
    head: [o.head],
    hair: [o.hair],
    hairColor: [o.hairColor],
    eyes: [o.eyes],
    eyebrows: [o.eyebrows],
    mouth: [o.mouth],
    nose: [o.nose],
    skinColor: [o.skinColor],
    glassesColor: [o.glassesColor],
    earringsColor: [o.earringsColor],
    hairAccessoriesColor: [o.hairAccessoriesColor],
    backgroundColor: [o.backgroundColor],
    ...optional('beard'),
    ...optional('earrings'),
    ...optional('freckles'),
    ...optional('glasses'),
    ...optional('hairAccessories'),
  } as LoreleiOptions
}

// Rendering is cheap but lists re-render often; keep recent results.
const CACHE_LIMIT = 300
const cache = new Map<string, string>()

/**
 * SVG data URI for a spec. Rendered as an <img> source: the browser treats
 * an SVG image as inert (no scripts, no external loads), and it stays crisp
 * at any size.
 */
export function avatarDataUri(spec: AvatarSpec): string {
  const key = JSON.stringify(spec.options)
  const hit = cache.get(key)
  if (hit) return hit
  const uri = createAvatar(lorelei, toLoreleiOptions(spec.options)).toDataUri()
  if (cache.size >= CACHE_LIMIT) {
    const oldest = cache.keys().next().value
    if (oldest !== undefined) cache.delete(oldest)
  }
  cache.set(key, uri)
  return uri
}
