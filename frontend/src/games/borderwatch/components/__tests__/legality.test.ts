import { describe, expect, it } from 'vitest'
import { borderwatchFixture } from '@/features/devtools/games-preview/borderwatchFixtures'
import { GAME_SCENARIOS } from '@/features/devtools/games-preview/fixtures'
import { borderwatchStateSchema } from '@/lib/schema-generated.zod'
import {
  ambushPayload,
  ambushTargets,
  canClaim,
  defectorPayload,
  defectorTargets,
  drawPayload,
  hasLegalPlay,
  moveDestinations,
  orderBlock,
  placementPosts,
  playBlock,
  redeployPayload,
  redeployTargets,
  scoutReturnCount,
  scoutReturnPayload,
  terrainPosts,
} from '../legality'
import type { BorderwatchState, Post } from '../types'

const ME = 'p-local'
const BOT = 'p-bot'

// mid fixture, posts (me / bot):
// 0 SAPPHIRE_4 SAPPHIRE_5 / AMBER_2 ORD_SQUIRE
// 1 secured by bot
// 2 CRIMSON_9 8 7 (full) / AMBER_5
// 3 blizzard: SLATE_9 / PURPLE_9 SAPPHIRE_9
// 4 empty
// 5 trench (capacity 4): AMBER_6 7 8 / CRIMSON_4 EMERALD_4 SLATE_4
// 6 secured by me
// 7 empty / SLATE_6 SLATE_7
// 8 EMERALD_2 / empty
function mid(overrides: Partial<BorderwatchState> = {}): BorderwatchState {
  return { ...borderwatchFixture('mid').state, ...overrides }
}

function withPosts(s: BorderwatchState, edit: (p: Post, i: number) => Post): BorderwatchState {
  return { ...s, posts: s.posts.map(edit) }
}

/** Every contested post full on my side. */
function allMineFull(s: BorderwatchState): BorderwatchState {
  return withPosts(s, p => {
    if (p.owner) return p
    const mine = p.sides[ME]
    const cards = [...mine.cards]
    while (cards.length < p.capacity) cards.push(`SLATE_${cards.length + 1}`)
    return { ...p, sides: { ...p.sides, [ME]: { ...mine, cards } } }
  })
}

describe('fixtures', () => {
  const scenarios = GAME_SCENARIOS.borderwatch as Parameters<typeof borderwatchFixture>[0][]

  it('every scenario matches the generated state schema', () => {
    for (const scenario of scenarios) {
      expect(() => borderwatchStateSchema.parse(borderwatchFixture(scenario).state)).not.toThrow()
    }
  })

  it('no card appears twice in a scenario (two Guard Champions exist)', () => {
    for (const scenario of scenarios) {
      const s = borderwatchFixture(scenario).state
      const cards = [
        ...s.discard,
        ...Object.values(s.hands).flat(),
        ...s.posts.flatMap(p => Object.values(p.sides).flatMap(sd => sd.cards)),
        ...s.posts.flatMap(p => [
          ...(p.blizzard ? ['ORD_BLIZZARD'] : []),
          ...(p.trench ? ['ORD_TRENCH'] : []),
        ]),
      ].filter(c => c !== 'ORD_CHAMPION')
      expect(cards.length, scenario).toBe(new Set(cards).size)
    }
  })
})

describe('troop and wild placement', () => {
  it('offers contested posts with an open slot on my side', () => {
    expect(placementPosts(mid(), ME)).toEqual([0, 3, 4, 5, 7, 8])
  })

  it('blocks troops and wilds when every contested side of mine is full', () => {
    const s = allMineFull(mid())
    expect(placementPosts(s, ME)).toEqual([])
    expect(playBlock(s, ME, 'CRIMSON_6')).toBe('noSlot')
    expect(playBlock(s, ME, 'ORD_VANGUARD')).toBe('noSlot')
  })

  it('treats a Trench post as capacity 4', () => {
    expect(placementPosts(mid(), ME)).toContain(5)
  })
})

describe('order limit', () => {
  it('allows an order card when I have played no more than my opponent', () => {
    expect(orderBlock(mid({ orders_played: { [ME]: 1, [BOT]: 1 } }), ME, 'ORD_SCOUT')).toBeNull()
  })

  it('blocks every order card once I am ahead, but never troops', () => {
    const s = mid({ orders_played: { [ME]: 2, [BOT]: 1 } })
    for (const card of ['ORD_SCOUT', 'ORD_AMBUSH', 'ORD_BLIZZARD', 'ORD_SQUIRE', 'ORD_CHAMPION']) {
      expect(playBlock(s, ME, card)).toBe('orderLimit')
    }
    expect(playBlock(s, ME, 'CRIMSON_6')).toBeNull()
  })

  it('blocks a second Guard Champion', () => {
    const s = mid({ champion_played: { [ME]: true, [BOT]: false } })
    expect(playBlock(s, ME, 'ORD_CHAMPION')).toBe('championLimit')
    expect(playBlock(s, ME, 'ORD_VANGUARD')).toBeNull()
  })
})

describe('terrain', () => {
  it('targets any contested post, full or not', () => {
    expect(terrainPosts(mid())).toEqual([0, 2, 3, 4, 5, 7, 8])
    expect(playBlock(allMineFull(mid()), ME, 'ORD_BLIZZARD')).toBeNull()
  })
})

describe('scout report', () => {
  it('is playable whenever the order limit allows', () => {
    expect(playBlock(mid(), ME, 'ORD_SCOUT')).toBeNull()
  })

  it('returns min(2, hand size) cards with the first on top', () => {
    expect(scoutReturnCount(mid(), ME)).toBe(2)
    expect(scoutReturnCount(mid({ hands: { [ME]: ['CRIMSON_6'], [BOT]: [] } }), ME)).toBe(1)
    expect(scoutReturnPayload(['CRIMSON_6', 'ORD_SCOUT'])).toEqual({
      action: 'scout_return',
      cards: ['CRIMSON_6', 'ORD_SCOUT'],
    })
  })
})

describe('redeploy', () => {
  it('targets only my cards on contested posts', () => {
    const targets = redeployTargets(mid(), ME)
    expect(targets).toContainEqual({ post: 2, card: 'CRIMSON_9' })
    // Post 6 is secured: its cards are locked.
    expect(targets.some(t => t.post === 6)).toBe(false)
    expect(targets.some(t => t.card === 'AMBER_2')).toBe(false)
  })

  it('moves to a different contested post with an open slot', () => {
    expect(moveDestinations(mid(), ME, 0)).toEqual([3, 4, 5, 7, 8])
  })

  it('stays playable with every side full because discarding is always allowed', () => {
    const s = allMineFull(mid())
    expect(moveDestinations(s, ME, 2)).toEqual([])
    expect(playBlock(s, ME, 'ORD_REDEPLOY')).toBeNull()
    expect(redeployPayload(2, 'CRIMSON_9', -1)).toEqual({
      action: 'play',
      card: 'ORD_REDEPLOY',
      post: 2,
      target: 'CRIMSON_9',
      to_post: -1,
    })
  })

  it('needs at least one card of mine on a contested post', () => {
    const s = withPosts(mid(), p =>
      p.owner ? p : { ...p, sides: { ...p.sides, [ME]: { ...p.sides[ME], cards: [] } } },
    )
    expect(playBlock(s, ME, 'ORD_REDEPLOY')).toBe('noTarget')
  })
})

describe('ambush', () => {
  it('targets any opponent card on a contested post, wilds included', () => {
    const targets = ambushTargets(mid(), ME)
    expect(targets).toContainEqual({ post: 0, card: 'ORD_SQUIRE' })
    expect(targets).toContainEqual({ post: 7, card: 'SLATE_7' })
    expect(targets.some(t => t.post === 1)).toBe(false)
    expect(ambushPayload(7, 'SLATE_7')).toEqual({
      action: 'play',
      card: 'ORD_AMBUSH',
      post: 7,
      target: 'SLATE_7',
    })
  })
})

describe('defector', () => {
  it('targets opponent troops only, never wild order cards', () => {
    const targets = defectorTargets(mid(), ME)
    expect(targets).toContainEqual({ post: 0, card: 'AMBER_2' })
    expect(targets.some(t => t.card === 'ORD_SQUIRE')).toBe(false)
  })

  it('needs an open slot on a different contested post', () => {
    // Only post 4 has room on my side: a troop on post 4 has nowhere to go.
    const s = withPosts(allMineFull(mid()), (p, i) => {
      if (i !== 4) return p
      return {
        ...p,
        sides: {
          [ME]: { ...p.sides[ME], cards: [] },
          [BOT]: { ...p.sides[BOT], cards: ['CRIMSON_2'] },
        },
      }
    })
    const targets = defectorTargets(s, ME)
    expect(targets.some(t => t.post === 4)).toBe(false)
    expect(targets).toContainEqual({ post: 7, card: 'SLATE_6' })
    expect(defectorPayload(7, 'SLATE_6', 4)).toEqual({
      action: 'play',
      card: 'ORD_DEFECTOR',
      post: 7,
      target: 'SLATE_6',
      to_post: 4,
    })
  })

  it('is blocked when no destination exists anywhere', () => {
    expect(playBlock(allMineFull(mid()), ME, 'ORD_DEFECTOR')).toBe('noTarget')
  })
})

describe('claims', () => {
  it('only in the claim phase and only when the server says the post is mine to claim', () => {
    const s = borderwatchFixture('claimable').state
    expect(canClaim(s, ME, 2)).toBe(true)
    expect(canClaim(s, BOT, 2)).toBe(false)
    expect(canClaim(s, ME, 3)).toBe(false)
    expect(canClaim({ ...s, phase: 'draw' }, ME, 2)).toBe(false)
  })

  it('never on a secured post', () => {
    const s = withPosts(borderwatchFixture('claimable').state, (p, i) =>
      i === 2 ? { ...p, owner: BOT } : p,
    )
    expect(canClaim(s, ME, 2)).toBe(false)
  })
})

describe('pass', () => {
  it('is only needed when no card in hand can be played', () => {
    expect(hasLegalPlay(mid(), ME)).toBe(true)
    const full = allMineFull(mid({ hands: { [ME]: ['CRIMSON_6', 'ORD_DEFECTOR'], [BOT]: [] } }))
    expect(hasLegalPlay(full, ME)).toBe(false)
    expect(hasLegalPlay({ ...full, hands: { [ME]: [], [BOT]: [] } }, ME)).toBe(false)
  })
})

describe('draw payloads', () => {
  it('uses scout_draw during a Scout Report', () => {
    expect(drawPayload('order', false)).toEqual({ action: 'draw', deck: 'order' })
    expect(drawPayload('troop', true)).toEqual({ action: 'scout_draw', deck: 'troop' })
  })
})
