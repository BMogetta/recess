/**
 * A private reveal: something only the local player saw (a Sniffer result,
 * a crate lost at random). `key` identifies the reveal across state updates,
 * so the same reveal seen again in a later state is not queued twice.
 */
export interface Reveal {
  key: string
}

export interface RevealQueue<T extends Reveal> {
  /** Reveals waiting to be read, oldest first. The first one is on screen. */
  queue: readonly T[]
  /** Every key ever queued, so a reveal that was dismissed never comes back. */
  seen: ReadonlySet<string>
}

export function emptyRevealQueue<T extends Reveal>(): RevealQueue<T> {
  return { queue: [], seen: new Set() }
}

/**
 * Adds `reveal` to the queue unless its key was queued before. Returns the
 * same object when nothing changed, so a React state setter can bail out.
 */
export function captureReveal<T extends Reveal>(
  state: RevealQueue<T>,
  reveal: T | null | undefined,
): RevealQueue<T> {
  if (!reveal || state.seen.has(reveal.key)) return state
  const seen = new Set(state.seen)
  seen.add(reveal.key)
  return { queue: [...state.queue, reveal], seen }
}

/** Drops the reveal on screen; the next one, if any, takes its place. */
export function dismissReveal<T extends Reveal>(state: RevealQueue<T>): RevealQueue<T> {
  if (state.queue.length === 0) return state
  return { queue: state.queue.slice(1), seen: state.seen }
}
