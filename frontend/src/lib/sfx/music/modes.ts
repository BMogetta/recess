/**
 * Which track of a place plays next. Pure: randomness comes in as `rng`, so
 * the player and the tests share the same logic.
 *
 * - `loop-one`: the first track, looped.
 * - `random-loop`: one track picked at random on entering the place, looped
 *   until the player leaves.
 * - `shuffle`: every track once in random order, then a new order; never the
 *   same track twice in a row, also across rounds.
 * - `ordered`: the tracks in list order, then again from the first.
 */

export type MusicMode = 'loop-one' | 'shuffle' | 'random-loop' | 'ordered'

/** Position in a place's track list. */
export interface MusicCursor {
  /** Index of the track playing now. */
  index: number
  /** Shuffle only: indices still to play in this round, next first. */
  queue: readonly number[]
}

export type Rng = () => number

/** Modes that keep playing the same track for the whole visit. */
export function repeatsOneTrack(mode: MusicMode): boolean {
  return mode === 'loop-one' || mode === 'random-loop'
}

function randomIndex(count: number, rng: Rng): number {
  return Math.min(count - 1, Math.floor(rng() * count))
}

/** A random order of `0..count-1` whose first entry is not `avoid`. */
function shuffledRound(count: number, rng: Rng, avoid?: number): number[] {
  const order = Array.from({ length: count }, (_, i) => i)
  for (let i = count - 1; i > 0; i--) {
    const j = randomIndex(i + 1, rng)
    ;[order[i], order[j]] = [order[j], order[i]]
  }
  if (count > 1 && order[0] === avoid) {
    const swap = 1 + randomIndex(count - 1, rng)
    ;[order[0], order[swap]] = [order[swap], order[0]]
  }
  return order
}

/** The cursor on entering a place with `count` tracks (count >= 1). */
export function firstCursor(mode: MusicMode, count: number, rng: Rng = Math.random): MusicCursor {
  switch (mode) {
    case 'random-loop':
      return { index: randomIndex(count, rng), queue: [] }
    case 'shuffle': {
      const [index, ...queue] = shuffledRound(count, rng)
      return { index, queue }
    }
    default:
      return { index: 0, queue: [] }
  }
}

/** The cursor after the current track ends. */
export function nextCursor(
  mode: MusicMode,
  count: number,
  cursor: MusicCursor,
  rng: Rng = Math.random,
): MusicCursor {
  switch (mode) {
    case 'loop-one':
    case 'random-loop':
      return cursor
    case 'ordered':
      return { index: (cursor.index + 1) % count, queue: [] }
    case 'shuffle': {
      const [index, ...queue] =
        cursor.queue.length > 0 ? cursor.queue : shuffledRound(count, rng, cursor.index)
      return { index, queue }
    }
  }
}
