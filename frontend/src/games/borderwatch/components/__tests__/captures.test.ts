import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { captureStates, detectCaptures, useCaptures } from '../captures'
import type { Post } from '../types'

function post(owner = ''): Post {
  return {
    owner,
    capacity: 3,
    blizzard: false,
    trench: false,
    claimable_by: '',
    sides: {},
  } as unknown as Post
}

function board(owners: Record<number, string> = {}): Post[] {
  return Array.from({ length: 9 }, (_, i) => post(owners[i] ?? ''))
}

const EMPTY = board().map(p => p.owner)

describe('detectCaptures', () => {
  it('finds nothing on the first state or a different board size', () => {
    expect(detectCaptures(null, board({ 2: 'a' }))).toEqual([])
    expect(detectCaptures(['', ''], board({ 2: 'a' }))).toEqual([])
  })

  it('finds posts that became secured, in post order', () => {
    const prev = board({ 4: 'b' }).map(p => p.owner)
    expect(detectCaptures(prev, board({ 4: 'b', 6: 'a', 1: 'b' }))).toEqual([
      { post: 1, owner: 'b' },
      { post: 6, owner: 'a' },
    ])
  })

  it('ignores posts that stay secured or go back to contested', () => {
    const prev = board({ 3: 'a', 5: 'b' }).map(p => p.owner)
    expect(detectCaptures(prev, board({ 3: 'a' }))).toEqual([])
  })

  it('puts the post the last action claimed last', () => {
    expect(detectCaptures(EMPTY, board({ 1: 'a', 5: 'a', 7: 'a' }), 1)).toEqual([
      { post: 5, owner: 'a' },
      { post: 7, owner: 'a' },
      { post: 1, owner: 'a' },
    ])
  })
})

describe('useCaptures', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  type Props = { posts: Post[]; claim?: number }

  function setup(animate = true, lastClaim?: number) {
    const initialProps: Props = { posts: board(), claim: lastClaim }
    return renderHook(
      ({ posts, claim }: Props) =>
        useCaptures(posts, { lastClaim: claim, animate, durationMs: 900 }),
      { initialProps },
    )
  }

  it('does not animate the board it first sees', () => {
    const { result } = renderHook(() =>
      useCaptures(board({ 2: 'a' }), { animate: true, durationMs: 900 }),
    )
    expect(result.current.playing).toBeNull()
    expect(result.current.announce).toEqual([])
  })

  it('plays several captures one at a time, in order', () => {
    const { result, rerender } = setup()
    rerender({ posts: board({ 3: 'a', 6: 'a' }) })
    expect(result.current.playing).toMatchObject({ post: 3, owner: 'a' })
    expect(result.current.pending).toEqual([6])
    expect(captureStates(result.current)).toEqual(
      new Map<number, unknown>([
        [6, 'pending'],
        [3, result.current.playing?.key],
      ]),
    )

    // A claim in a later state queues behind the ones still playing.
    rerender({ posts: board({ 3: 'a', 6: 'a', 0: 'b' }) })
    expect(result.current.pending).toEqual([6, 0])

    act(() => vi.advanceTimersByTime(900))
    expect(result.current.playing).toMatchObject({ post: 6 })
    expect(result.current.pending).toEqual([0])
    act(() => vi.advanceTimersByTime(900))
    expect(result.current.playing).toMatchObject({ post: 0, owner: 'b' })
    act(() => vi.advanceTimersByTime(900))
    expect(result.current.playing).toBeNull()
    expect(captureStates(result.current).size).toBe(0)
  })

  it('gives every capture its own key', () => {
    const { result, rerender } = setup()
    rerender({ posts: board({ 3: 'a' }) })
    const first = result.current.playing?.key
    act(() => vi.advanceTimersByTime(900))
    rerender({ posts: board({ 3: 'a', 4: 'a' }) })
    expect(result.current.playing?.key).not.toBe(first)
  })

  it('queues nothing without motion but still announces', () => {
    const { result, rerender } = setup(false)
    rerender({ posts: board({ 2: 'b', 8: 'a' }) })
    expect(result.current.playing).toBeNull()
    expect(result.current.pending).toEqual([])
    expect(result.current.announce.map(c => c.post)).toEqual([2, 8])
  })

  it('drops the queue when motion is turned off mid-way', () => {
    const { result, rerender } = renderHook(
      ({ posts, animate }: { posts: Post[]; animate: boolean }) =>
        useCaptures(posts, { animate, durationMs: 900 }),
      { initialProps: { posts: board(), animate: true } },
    )
    rerender({ posts: board({ 1: 'a', 2: 'a' }), animate: true })
    expect(result.current.playing).not.toBeNull()
    rerender({ posts: board({ 1: 'a', 2: 'a' }), animate: false })
    expect(result.current.playing).toBeNull()
    expect(result.current.pending).toEqual([])
  })

  it('leaves the claimed post to the last action line', () => {
    const { result, rerender } = setup()
    rerender({ posts: board({ 2: 'a' }), claim: 2 })
    expect(result.current.playing).toMatchObject({ post: 2 })
    expect(result.current.announce).toEqual([])

    // A stalemate secures several posts at once: all but the claim are read.
    rerender({ posts: board({ 2: 'a', 4: 'b', 5: 'a' }), claim: 2 })
    expect(result.current.announce.map(c => c.post)).toEqual([4, 5])
  })

  it('clears the announcement with the next state, so it is never repeated', () => {
    const { result, rerender } = setup()
    rerender({ posts: board({ 4: 'b' }) })
    expect(result.current.announce.map(c => c.post)).toEqual([4])
    rerender({ posts: board({ 4: 'b' }), claim: 7 })
    expect(result.current.announce).toEqual([])
  })

  it('drops queued captures that a new state undid', () => {
    const { result, rerender } = setup()
    rerender({ posts: board({ 1: 'a', 2: 'a', 3: 'b' }) })
    expect(result.current.pending).toEqual([2, 3])
    rerender({ posts: board({ 1: 'a' }) })
    expect(result.current.playing).toMatchObject({ post: 1 })
    expect(result.current.pending).toEqual([])
  })
})
