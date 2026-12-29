import { useEffect, useRef, useState } from 'react'

/** Phases of a roll. `fade` is the reduced-motion stand-in for toss + landing. */
export type RollPhase = 'settled' | 'tumbling' | 'landing' | 'fade'

/** Toss, bounce and settle. Long enough to read as physical, short enough to not stall play. */
export const LAND_MS = 1100
export const FADE_MS = 180

interface Options<V> {
  value: V | null
  rollKey: string | number | undefined
  reduced: boolean
  delayMs?: number
  onSettled?: (value: V) => void
}

/**
 * Drives a roll toward a value decided elsewhere (the server). A new rollKey
 * starts a roll even if the value repeats; a null value tumbles until the
 * real one arrives, then lands on it. Timing is timer-based so the outcome
 * never depends on an animation callback.
 */
export function useRoll<V>({ value, rollKey, reduced, delayMs = 0, onSettled }: Options<V>) {
  const [phase, setPhase] = useState<RollPhase>(value === null ? 'tumbling' : 'settled')
  const [settledValue, setSettledValue] = useState<V | null>(value)
  const [rollId, setRollId] = useState(0)
  const firstKey = useRef(rollKey)
  const onSettledRef = useRef(onSettled)
  onSettledRef.current = onSettled

  // A new key starts a roll.
  // biome-ignore lint/correctness/useExhaustiveDependencies: only a key change starts a roll
  useEffect(() => {
    if (rollKey === firstKey.current) return
    firstKey.current = rollKey
    setRollId(n => n + 1)
    setSettledValue(null)
    setPhase(value === null ? 'tumbling' : reduced ? 'fade' : 'landing')
  }, [rollKey])

  // The result arrived while tumbling: land on it.
  useEffect(() => {
    if (phase === 'tumbling' && value !== null) setPhase(reduced ? 'fade' : 'landing')
  }, [phase, value, reduced])

  // Landing (or fading) ends in a settle on exactly the given value.
  useEffect(() => {
    if ((phase !== 'landing' && phase !== 'fade') || value === null) return
    const ms = (phase === 'fade' ? FADE_MS : LAND_MS) + (phase === 'landing' ? delayMs : 0)
    const t = window.setTimeout(() => {
      setSettledValue(value)
      setPhase('settled')
      onSettledRef.current?.(value)
    }, ms)
    return () => window.clearTimeout(t)
  }, [phase, value, delayMs])

  return { phase, settledValue, rollId }
}

/** Faces flashing past during a tumble: display only, never the outcome. */
export function useTumbleFace(active: boolean, sides: number, intervalMs = 85): number {
  const [face, setFace] = useState(1)
  useEffect(() => {
    if (!active) return
    const t = window.setInterval(() => setFace(1 + Math.floor(Math.random() * sides)), intervalMs)
    return () => window.clearInterval(t)
  }, [active, sides, intervalMs])
  return face
}
