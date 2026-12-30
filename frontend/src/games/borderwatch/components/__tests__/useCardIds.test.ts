import { renderHook } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { borderwatchFixture } from '@/features/devtools/games-preview/borderwatchFixtures'
import type { BorderwatchState } from '../types'
import { handAnchor, sideKey, useCardIds } from '../useCardIds'

const ME = 'p-local'
const BOT = 'p-bot'

function withSide(s: BorderwatchState, post: number, player: string, cards: string[]) {
  return {
    ...s,
    posts: s.posts.map((p, i) =>
      i === post ? { ...p, sides: { ...p.sides, [player]: { ...p.sides[player], cards } } } : p,
    ),
  }
}

describe('useCardIds', () => {
  const base = borderwatchFixture('mid').state

  it('keeps a played card id from the hand onto its post side', () => {
    const { result, rerender } = renderHook(({ s }) => useCardIds(s, ME), {
      initialProps: { s: base },
    })
    const handCard = result.current.hand.find(h => h.data === 'CRIMSON_6')
    expect(handCard).toBeDefined()
    // Nothing flies on the first render.
    expect(result.current.board[sideKey(4, ME)].every(e => e.enterFrom === undefined)).toBe(true)

    const played = withSide(
      { ...base, hands: { ...base.hands, [ME]: base.hands[ME].filter(c => c !== 'CRIMSON_6') } },
      4,
      ME,
      [...base.posts[4].sides[ME].cards, 'CRIMSON_6'],
    )
    rerender({ s: played })
    const side = result.current.board[sideKey(4, ME)]
    expect(side[side.length - 1].id).toBe(handCard?.id)
  })

  it('brings an opponent card out of their hidden hand', () => {
    const { result, rerender } = renderHook(({ s }) => useCardIds(s, ME), {
      initialProps: { s: base },
    })
    rerender({ s: withSide(base, 4, BOT, [...base.posts[4].sides[BOT].cards, 'SLATE_2']) })
    const side = result.current.board[sideKey(4, BOT)]
    expect(side[side.length - 1].enterFrom).toBe(handAnchor(BOT))
  })

  it('moves a board card to the discard pile with the same id', () => {
    const { result, rerender } = renderHook(({ s }) => useCardIds(s, ME), {
      initialProps: { s: base },
    })
    const target = result.current.board[sideKey(7, BOT)].find(e => e.data === 'SLATE_7')
    expect(target).toBeDefined()
    const ambushed = withSide(
      { ...base, discard: [...base.discard, 'SLATE_7'] },
      7,
      BOT,
      base.posts[7].sides[BOT].cards.filter(c => c !== 'SLATE_7'),
    )
    rerender({ s: ambushed })
    const top = result.current.discard[result.current.discard.length - 1]
    expect(top.id).toBe(target?.id)
  })
})
