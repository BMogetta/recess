import { useEffect, useState } from 'react'

function matches(query: string): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false
  return window.matchMedia(query).matches
}

/**
 * Whether a CSS media query matches, kept in sync on change. Use the same
 * `max-width` breakpoints as the stylesheets (640 / 768 / 1024 / 1280) so a
 * component that renders a different structure switches exactly where its
 * CSS does.
 */
export function useMediaQuery(query: string): boolean {
  const [match, setMatch] = useState(() => matches(query))

  useEffect(() => {
    if (typeof window.matchMedia !== 'function') return
    const mq = window.matchMedia(query)
    const onChange = () => setMatch(mq.matches)
    onChange()
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [query])

  return match
}
