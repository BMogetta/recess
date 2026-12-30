import { describe, expect, it } from 'vitest'
// Shared with the Go suite (shared/avatar): both sides must produce exactly
// these specs, so the default face is the same before and after a profile
// loads.
import fixtures from '../../../../../shared/avatar/testdata/defaults.json' with { type: 'json' }
import {
  AVATAR_NONE,
  AVATAR_OPTION_KEYS,
  AVATAR_OPTION_VALUES,
  defaultAvatarSpec,
  parseAvatarSpec,
  randomAvatarSpec,
} from '../avatarSpec'
import { avatarDataUri, toLoreleiOptions } from '../renderAvatar'

describe('defaultAvatarSpec', () => {
  it('matches the Go implementation on the shared fixture', () => {
    expect(fixtures.length).toBeGreaterThan(0)
    for (const { player_id, spec } of fixtures) {
      expect(defaultAvatarSpec(player_id)).toEqual(spec)
    }
  })

  it('is deterministic and valid', () => {
    const id = '3f2b8c1e-5d4a-4e7b-9c6d-2a1f0e9b8c7d'
    expect(defaultAvatarSpec(id)).toEqual(defaultAvatarSpec(id))
    expect(parseAvatarSpec(defaultAvatarSpec(id))).not.toBeNull()
  })

  it('gives different players different faces', () => {
    expect(defaultAvatarSpec('player-a')).not.toEqual(defaultAvatarSpec('player-b'))
  })
})

describe('randomAvatarSpec', () => {
  it('only produces values from the schema enums', () => {
    for (let i = 0; i < 50; i++) {
      expect(parseAvatarSpec(randomAvatarSpec())).not.toBeNull()
    }
  })

  it('covers every option key', () => {
    expect(Object.keys(randomAvatarSpec().options).sort()).toEqual([...AVATAR_OPTION_KEYS].sort())
  })
})

describe('parseAvatarSpec', () => {
  it('rejects values outside the enums', () => {
    const spec = defaultAvatarSpec('x')
    expect(
      parseAvatarSpec({ ...spec, options: { ...spec.options, hairColor: '000000"/><script>' } }),
    ).toBeNull()
    expect(parseAvatarSpec({ ...spec, style: 'avataaars' })).toBeNull()
    expect(
      parseAvatarSpec({ ...spec, options: { ...spec.options, extra: 'variant01' } }),
    ).toBeNull()
  })
})

describe('rendering', () => {
  it('pins every part and turns "none" into a zero probability', () => {
    const spec = defaultAvatarSpec('x')
    const options = toLoreleiOptions({ ...spec.options, glasses: AVATAR_NONE, beard: 'variant02' })
    expect(options).toMatchObject({
      hair: [spec.options.hair],
      glassesProbability: 0,
      beard: ['variant02'],
      beardProbability: 100,
    })
  })

  it('renders an SVG data URI, the same one for the same spec', () => {
    const spec = defaultAvatarSpec('render-me')
    const uri = avatarDataUri(spec)
    expect(uri.startsWith('data:image/svg+xml')).toBe(true)
    expect(avatarDataUri(spec)).toBe(uri)
    const other = {
      ...spec,
      options: {
        ...spec.options,
        hair: AVATAR_OPTION_VALUES.hair.find(h => h !== spec.options.hair)!,
      },
    }
    expect(avatarDataUri(other)).not.toBe(uri)
  })
})
