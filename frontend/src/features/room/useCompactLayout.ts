import { useEffect, useState } from 'react'

// Matches the 1024px breakpoint in Room.module.css: at or below it the room
// stacks into one column and chat moves from the side column into a sheet.
const COMPACT_QUERY = '(max-width: 1024px)'

function matches(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false
  return window.matchMedia(COMPACT_QUERY).matches
}

/** True while the room uses its stacked, single-column layout. */
export function useCompactLayout(): boolean {
  const [compact, setCompact] = useState(matches)
  useEffect(() => {
    if (typeof window.matchMedia !== 'function') return
    const mq = window.matchMedia(COMPACT_QUERY)
    const onChange = () => setCompact(mq.matches)
    onChange()
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [])
  return compact
}
