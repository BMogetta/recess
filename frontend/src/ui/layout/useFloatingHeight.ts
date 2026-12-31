import { useLayoutEffect, useRef, useState } from 'react'

/** Space kept between a floating status bar and the board at fit. */
const FLOATING_GAP = 8

/**
 * Height a table's status bar takes over the board while it floats there
 * (compact tables put it `position: absolute` over the felt), for the board
 * stage's `insets`; 0 while it sits in a seat or is empty.
 */
export function useFloatingHeight<T extends HTMLElement>() {
  const ref = useRef<T | null>(null)
  const [height, setHeight] = useState(0)
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const measure = () =>
      setHeight(
        getComputedStyle(el).position === 'absolute' && el.offsetHeight > 0
          ? el.offsetHeight + FLOATING_GAP
          : 0,
      )
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  return [ref, height] as const
}
