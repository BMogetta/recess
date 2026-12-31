import { useCallback, useLayoutEffect, useState } from 'react'
import { readPlane } from '@/ui/plane'

/** Space kept between a status bar and the board content at fit. */
const FLOATING_GAP = 8

/**
 * How far a table's status bar reaches up over the board cell, for the board
 * stage's `insets.bottom`, so the fit view keeps the board clear of it. That
 * covers both a bar floating over the felt (compact tables) and a tall bar
 * growing up from the bottom seat's side column (wide tables); 0 while the
 * bar stays below the board or is empty.
 *
 * On a tilted table the board lies on a plane in perspective while the bar
 * may not, so the overlap is measured in the plane's own pixels, the unit of
 * the stage insets.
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
      const boardBox = board.getBoundingClientRect()
      const barTop = el.getBoundingClientRect().top
      const plane = readPlane(board)
      let overlap = boardBox.bottom - barTop
      if (plane) {
        const r = plane.rectToLocal(boardBox)
        const top = plane.toLocal({ x: boardBox.left + boardBox.width / 2, y: barTop }).y
        overlap = r.y + r.height - top
      }
      setHeight(overlap > 0 ? Math.ceil(overlap) + FLOATING_GAP : 0)
    }
    measure()
    // The table perspective changes the board's geometry without resizing
    // anything: measure again once the plane has settled into it.
    const host = board?.closest('[data-table-plane]')
    const onTransitionEnd = (e: Event) => {
      if (e.target === host) measure()
    }
    host?.addEventListener('transitionend', onTransitionEnd)
    const mo =
      typeof MutationObserver === 'undefined'
        ? null
        : new MutationObserver(() => requestAnimationFrame(measure))
    mo?.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['data-table-tilt'],
    })
    const ro = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(measure)
    ro?.observe(el)
    if (board) ro?.observe(board)
    return () => {
      host?.removeEventListener('transitionend', onTransitionEnd)
      mo?.disconnect()
      ro?.disconnect()
    }
  }, [el])

  return [ref, height] as const
}
