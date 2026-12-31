import { describe, expect, it } from 'vitest'
import { postDataAttrs, postView } from '../postView'
import type { Post, Side } from '../types'

const ME = 'p-me'
const OPP = 'p-opp'

function side(cards: string[] = []): Side {
  return { cards, filled_at: 0, complete: false, formation: { tier: '', sum: 0 } }
}

function post(over: Partial<Post> = {}, mine: string[] = [], theirs: string[] = []): Post {
  return {
    owner: '',
    blizzard: false,
    trench: false,
    capacity: 3,
    claimable_by: '',
    sides: { [ME]: side(mine), [OPP]: side(theirs) },
    ...over,
  }
}

describe('postView', () => {
  it('numbers posts from 1', () => {
    expect(postView(post(), 0, ME, OPP).n).toBe(1)
    expect(postView(post(), 8, ME, OPP).n).toBe(9)
  })

  it('reads an untouched post as contested and empty', () => {
    expect(postView(post(), 0, ME, OPP)).toEqual({
      n: 1,
      control: 'contested',
      claim: null,
      occupied: false,
      blizzard: false,
      trench: false,
    })
  })

  it('marks a post occupied when either side has a card', () => {
    expect(postView(post({}, ['CRIMSON_1']), 0, ME, OPP).occupied).toBe(true)
    expect(postView(post({}, [], ['SLATE_2']), 0, ME, OPP).occupied).toBe(true)
  })

  it('maps the owner to the bottom player or the opponent', () => {
    expect(postView(post({ owner: ME }), 0, ME, OPP).control).toBe('self')
    expect(postView(post({ owner: OPP }), 0, ME, OPP).control).toBe('opp')
    // A spectator's board puts seat 2 at the bottom: sides follow `self`.
    expect(postView(post({ owner: ME }), 0, OPP, ME).control).toBe('opp')
  })

  it('reads the claimant of a contested post', () => {
    expect(postView(post({ claimable_by: ME }), 0, ME, OPP).claim).toBe('self')
    expect(postView(post({ claimable_by: OPP }), 0, ME, OPP).claim).toBe('opp')
  })

  it('ignores a claimant once the post is secured', () => {
    const v = postView(post({ owner: OPP, claimable_by: ME }), 0, ME, OPP)
    expect(v.control).toBe('opp')
    expect(v.claim).toBeNull()
  })

  it('treats unknown player ids as nobody', () => {
    expect(postView(post({ claimable_by: 'p-x' }), 0, ME, OPP).claim).toBeNull()
    expect(postView(post({ owner: 'p-x' }), 0, ME, OPP).control).toBe('contested')
  })

  it('carries terrain', () => {
    const v = postView(post({ blizzard: true, trench: true, capacity: 4 }), 0, ME, OPP)
    expect(v.blizzard).toBe(true)
    expect(v.trench).toBe(true)
  })
})

describe('postDataAttrs', () => {
  it('sets only the attributes that apply', () => {
    expect(postDataAttrs(postView(post(), 0, ME, OPP))).toEqual({
      'data-control': 'contested',
      'data-claim': undefined,
      'data-occupied': undefined,
      'data-blizzard': undefined,
      'data-trench': undefined,
    })
    expect(
      postDataAttrs(postView(post({ claimable_by: OPP, blizzard: true }, ['A_1']), 0, ME, OPP)),
    ).toEqual({
      'data-control': 'contested',
      'data-claim': 'opp',
      'data-occupied': true,
      'data-blizzard': true,
      'data-trench': undefined,
    })
  })
})
