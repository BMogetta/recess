import { useEffect, useState } from 'react'

/**
 * The count a row of game pieces showed before its latest gains. Pieces at
 * indexes from the returned value up to `count` were gained in the last
 * `windowMs` and can play a flourish; after the window the value catches up.
 * A drop resets it at once, so lost pieces never animate. Gains inside one
 * window share it: the window restarts and every piece gained in it stays
 * fresh until it ends.
 */
export function useSettledCount(count: number, windowMs: number): number {
  const [settled, setSettled] = useState(count)
  useEffect(() => {
    if (count <= settled) {
      if (count !== settled) setSettled(count)
      return
    }
    const id = window.setTimeout(() => setSettled(count), windowMs)
    return () => window.clearTimeout(id)
  }, [count, settled, windowMs])
  return Math.min(settled, count)
}
