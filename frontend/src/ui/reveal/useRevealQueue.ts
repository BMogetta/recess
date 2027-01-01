import { useCallback, useEffect, useState } from 'react'
import { captureReveal, dismissReveal, emptyRevealQueue, type Reveal } from './revealQueue'

export interface RevealQueueHandle<T extends Reveal> {
  /** The reveal to show now, or null. */
  current: T | null
  /** Reveals waiting behind the current one. */
  waiting: number
  /** Closes the current reveal. */
  dismiss: () => void
}

/**
 * Keeps private reveals until the player dismisses them. Pass the reveal the
 * latest state carries (or null): servers often drop a reveal on the next
 * move, which with bots is a second later, so it is captured the moment it
 * arrives and stays queued, one dialog at a time, however many moves follow.
 */
export function useRevealQueue<T extends Reveal>(incoming: T | null): RevealQueueHandle<T> {
  const [state, setState] = useState(emptyRevealQueue<T>)

  // Keyed on the reveal's identity: a new object for the same reveal on
  // every state update must not re-run the capture.
  // biome-ignore lint/correctness/useExhaustiveDependencies: the key is the identity
  useEffect(() => {
    if (incoming) setState(s => captureReveal(s, incoming))
  }, [incoming?.key])

  const dismiss = useCallback(() => setState(dismissReveal), [])

  return {
    current: state.queue[0] ?? null,
    waiting: Math.max(0, state.queue.length - 1),
    dismiss,
  }
}
