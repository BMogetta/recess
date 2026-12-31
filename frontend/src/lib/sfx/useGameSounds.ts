import { useEffect, useRef } from 'react'
import { type GameSounds, playSound, type SessionSoundEvent } from './gameSounds'

/** An event to sound, optionally after a delay (scaled by animation speed). */
export type SoundStep<E extends string> =
  E | SessionSoundEvent | { event: E | SessionSoundEvent; delayMs: number }

/**
 * Turns two consecutive game states into the events to sound. `prev` is null
 * on the first render, so a renderer can tell a fresh deal from a reload.
 */
export type SoundDeriver<S, E extends string> = (prev: S | null, next: S) => readonly SoundStep<E>[]

/**
 * Plays the events `derive` finds each time the game state changes. Delayed
 * steps still waiting when the renderer unmounts are cancelled.
 */
export function useGameSounds<S, E extends string>(
  game: GameSounds<E>,
  state: S,
  derive: SoundDeriver<S, E>,
): void {
  const prev = useRef<S | null>(null)
  // Delayed cues not yet played, each with the latest time it can fire (the
  // unscaled delay: the animation speed only shortens it).
  const pending = useRef<{ cancel: () => void; until: number }[]>([])
  const deriveRef = useRef(derive)
  deriveRef.current = derive

  useEffect(() => {
    if (prev.current === state) return
    const steps = deriveRef.current(prev.current, state)
    prev.current = state
    const now = Date.now()
    pending.current = pending.current.filter(p => p.until > now)
    for (const step of steps) {
      if (typeof step === 'string') playSound(game, step)
      else
        pending.current.push({
          cancel: playSound(game, step.event, { delayMs: step.delayMs }),
          until: now + step.delayMs,
        })
    }
  }, [game, state])

  useEffect(
    () => () => {
      for (const p of pending.current) p.cancel()
      pending.current = []
    },
    [],
  )
}
