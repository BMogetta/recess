import { describe, expect, it } from 'vitest'
import { captureReveal, dismissReveal, emptyRevealQueue } from '../revealQueue'

interface R {
  key: string
  card: string
}

describe('revealQueue', () => {
  it('queues a new reveal and skips an empty one', () => {
    const empty = emptyRevealQueue<R>()
    expect(captureReveal(empty, null)).toBe(empty)
    const one = captureReveal(empty, { key: 'a', card: 'swap' })
    expect(one.queue).toEqual([{ key: 'a', card: 'swap' }])
  })

  it('does not queue the same reveal twice, even after it was dismissed', () => {
    let q = captureReveal(emptyRevealQueue<R>(), { key: 'a', card: 'swap' })
    const again = captureReveal(q, { key: 'a', card: 'swap' })
    expect(again).toBe(q)
    q = dismissReveal(q)
    expect(q.queue).toEqual([])
    expect(captureReveal(q, { key: 'a', card: 'swap' }).queue).toEqual([])
  })

  it('keeps reveals in arrival order, one on screen at a time', () => {
    let q = emptyRevealQueue<R>()
    q = captureReveal(q, { key: 'a', card: 'swap' })
    q = captureReveal(q, { key: 'b', card: 'root' })
    expect(q.queue.map(r => r.key)).toEqual(['a', 'b'])
    q = dismissReveal(q)
    expect(q.queue.map(r => r.key)).toEqual(['b'])
    q = dismissReveal(q)
    expect(dismissReveal(q)).toBe(q)
  })
})
