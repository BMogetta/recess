/**
 * Game sound maps. Each game package declares every event it can sound (its
 * own events plus the session events below) and the sound we chose for it,
 * in its `sounds.ts`, exported through its barrel and listed in
 * `GAME_SOUNDS` (games/registry). Players do not pick game sounds; they only
 * set the volume (`volume_sfx`), mute and animation speed.
 */

import { type CueOptions, playCue, type SoundMap } from './soundMap'

/**
 * Session events every game has, played by the shared game page (start and
 * results), the game socket (turn) and the turn timer (warning).
 */
export const SESSION_SOUND_EVENTS = [
  'start',
  'my_turn',
  'timer_warning',
  'win',
  'lose',
  'tie',
] as const

export type SessionSoundEvent = (typeof SESSION_SOUND_EVENTS)[number]

/** A game's full map: its own events E plus the session events. */
export type GameSoundMap<E extends string = string> = SoundMap<E | SessionSoundEvent>

/** A game's sound declaration: every event it has, and the map. */
export interface GameSounds<E extends string = string> {
  readonly events: readonly (E | SessionSoundEvent)[]
  readonly map: GameSoundMap<E>
}

/**
 * Declares a game's sounds. The event list stays available at runtime so a
 * test can check the map covers exactly the declared events.
 */
export function defineGameSounds<const E extends string>(
  events: readonly E[],
  map: GameSoundMap<E>,
): GameSounds<E> {
  return { events: [...SESSION_SOUND_EVENTS, ...events], map }
}

/**
 * Plays a game event's sound. A no-op when the game has no sounds, the event
 * has no sound or its file is missing. Returns a cancel function for a
 * delayed cue (see CueOptions.delayMs).
 */
export function playSound<E extends string>(
  game: GameSounds<E> | undefined,
  event: E | SessionSoundEvent,
  options: Pick<CueOptions, 'delayMs'> = {},
): () => void {
  return playCue(game?.map[event], { ...options, category: 'game' })
}
