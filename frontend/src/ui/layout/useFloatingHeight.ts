import { useCallback, useLayoutEffect, useState } from 'react'

/** Space kept between a status bar and the board content at fit. */
const FLOATING_GAP = 8

/**
 * How far a table's status bar reaches up over the board cell, for the board
 * stage's `insets.bottom`, so the fit view keeps the board clear of it. That
 * covers both a bar floating over the felt (compact tables) and a tall bar
 * growing up from the bottom seat's side column (wide tables); 0 while the
 * bar stays below the board or is empty.
 *
 * Returns a callback ref, so it follows the bar when it moves to another
 * element.
 */
export function useFloatingHeight<T extends HTMLElement>() {
  const [el, setEl] = useState<T | null>(null)
  const [height, setHeight] = useState(0)
  const ref = useCallback((node: T | null) => setEl(node), [])

  useLayoutEffect(() => {
    if (!el) return
    const board = el.closest('[data-game-table]')?.querySelector('[data-gt-board]')
    const measure = () => {
      if (!board || el.offsetHeight === 0) {
        setHeight(0)
        return
      }
      const overlap = board.getBoundingClientRect().bottom - el.getBoundingClientRect().top
      setHeight(overlap > 0 ? Math.ceil(overlap) + FLOATING_GAP : 0)
    }
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    if (board) ro.observe(board)
    return () => ro.disconnect()
  }, [el])

  return [ref, height] as const
}
