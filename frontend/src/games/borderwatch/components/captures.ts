import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { Post } from './types'
import type { PostCapture } from './Watchtower'

/** A post that became secured between two states. @package */
export interface Capture {
  /** 0-based post index. */
  post: number
  /** Player id of the new holder. */
  owner: string
}

/** A capture waiting for, or playing, its animation. @package */
export interface QueuedCapture extends Capture {
  /** Unique per capture, so a replay restarts the animation. */
  key: number
}

/** Length of one capture animation at normal speed, in seconds. @package */
export const CAPTURE_SECONDS = 0.9

/**
 * Posts secured in `posts` that were not secured (or held by someone else)
 * in `prev`, the owners of the previous state. Captures come in post order,
 * except the post the last action claimed, which comes last: it was the
 * final claim of the update. No previous state (first render) or a different
 * board size means a fresh board, never a capture.
 * @package
 */
export function detectCaptures(
  prev: readonly string[] | null,
  posts: readonly Post[],
  lastClaim?: number,
): Capture[] {
  if (!prev || prev.length !== posts.length) return []
  const found: Capture[] = []
  posts.forEach((p, post) => {
    if (p.owner !== '' && p.owner !== prev[post]) found.push({ post, owner: p.owner })
  })
  const last = found.findIndex(c => c.post === lastClaim)
  if (last >= 0) found.push(...found.splice(last, 1))
  return found
}

interface Options {
  /** Post the last action claimed, if the last action was a claim. */
  lastClaim?: number
  /** False with reduced motion or speed none: nothing queues or plays. */
  animate: boolean
  /** Duration of one animation in milliseconds (already speed scaled). */
  durationMs: number
}

/** @package */
export interface CaptureFeed {
  /** The capture animating now. */
  playing: QueuedCapture | null
  /** Posts whose animation is queued behind the playing one. */
  pending: number[]
  /**
   * Captures of the latest state that the last action line does not already
   * announce (it names the post a claim secured). Empty again with the next
   * state, so the live region never repeats them.
   */
  announce: QueuedCapture[]
}

/**
 * Watches post ownership across states and feeds the capture animations:
 * one at a time, in order, each for `durationMs`. Detection runs in a layout
 * effect so a queued post never paints its final flag before its turn. The
 * queue is visual only: the board stays interactive throughout.
 * @package
 */
export function useCaptures(posts: readonly Post[], options: Options): CaptureFeed {
  const { lastClaim, animate, durationMs } = options
  const prev = useRef<string[] | null>(null)
  const nextKey = useRef(0)
  const [queue, setQueue] = useState<QueuedCapture[]>([])
  const [announce, setAnnounce] = useState<QueuedCapture[]>([])

  // Runs once per server state (a new posts array); lastClaim and animate
  // are read from that same render.
  // biome-ignore lint/correctness/useExhaustiveDependencies: keyed on the state, see above
  useLayoutEffect(() => {
    const found = detectCaptures(prev.current, posts, lastClaim)
    prev.current = posts.map(p => p.owner)
    const items = found.map(c => {
      nextKey.current += 1
      return { ...c, key: nextKey.current }
    })
    const spoken = items.filter(c => c.post !== lastClaim)
    setAnnounce(a => (a.length === 0 && spoken.length === 0 ? a : spoken))
    // Drop queued captures the new state undid (a new game, a replay
    // scrubbed back), then queue the new ones.
    setQueue(q => {
      const kept = q.filter(c => posts[c.post]?.owner === c.owner)
      if (!animate || items.length === 0) return kept.length === q.length ? q : kept
      return [...kept, ...items]
    })
  }, [posts])

  // Turning motion off mid-queue shows every final state at once.
  useEffect(() => {
    if (!animate) setQueue(q => (q.length === 0 ? q : []))
  }, [animate])

  const head = queue[0]?.key
  // biome-ignore lint/correctness/useExhaustiveDependencies: restarts only when the head of the queue changes
  useEffect(() => {
    if (head === undefined) return
    const id = setTimeout(() => setQueue(q => q.slice(1)), durationMs)
    return () => clearTimeout(id)
  }, [head])

  return {
    playing: queue[0] ?? null,
    pending: queue.slice(1).map(c => c.post),
    announce,
  }
}

/** Capture state per post index, for the board. @package */
export function captureStates(feed: CaptureFeed): Map<number, PostCapture> {
  const out = new Map<number, PostCapture>()
  for (const post of feed.pending) out.set(post, 'pending')
  if (feed.playing) out.set(feed.playing.post, feed.playing.key)
  return out
}
