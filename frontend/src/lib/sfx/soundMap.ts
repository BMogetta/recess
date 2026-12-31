/**
 * Sound maps: a fixed set of named events, each with an optional catalog
 * sound. Game sounds (gameSounds.ts) and UI sound profiles (uiSounds.ts) are
 * both sound maps; background music can be one too (events such as `lobby`
 * or `in_game`, played on the `music` category so `volume_music` applies).
 *
 * A map lists every event up front. `null` means the event has no sound yet,
 * and a catalog key whose URL is still empty means the file is missing; both
 * play nothing, so a map can be declared in full before the files exist.
 */

import { MOTION_SCALE, motionMode } from '@/lib/preferences'
import { useSettingsStore } from '@/stores/settingsStore'
import { CATALOG, type SfxId } from './catalog'
import { type SfxCategory, sfx } from './engine'

/** The sound of one event, or null for silence. */
export type SoundCue = SfxId | null

/** Every event of E with its sound. Completeness is checked by the type. */
export type SoundMap<E extends string> = { readonly [K in E]: SoundCue }

export interface CueOptions {
  /** Volume channel and gating; defaults to the catalog key's category. */
  category?: SfxCategory
  /**
   * Wait before playing, to land the sound with an animation. It is scaled
   * by the animation speed preference (half at fast, none when animations
   * are off), like the animation it follows.
   */
  delayMs?: number
}

/** True when the cue names a catalog entry that has at least one file. */
export function cueHasFile(cue: SoundCue | undefined): cue is SfxId {
  if (!cue || !(cue in CATALOG)) return false
  const entry = CATALOG[cue] as string | readonly string[]
  return typeof entry === 'string' ? entry.length > 0 : entry.some(u => u.length > 0)
}

/** The distinct catalog sounds a map uses, to warm the cache with. */
export function cuesOf(map: Readonly<Record<string, SoundCue>> | undefined): SfxId[] {
  return [...new Set(Object.values(map ?? {}).filter(cueHasFile))]
}

const noop = () => {}

/**
 * Plays a cue. Silent, never throws, for a null cue, an unknown key or a
 * missing file. Returns a function that cancels a delayed cue.
 */
export function playCue(cue: SoundCue | undefined, options: CueOptions = {}): () => void {
  if (!cueHasFile(cue)) return noop
  const play = () => sfx.play(cue, options.category ? { category: options.category } : {})
  const delay = (options.delayMs ?? 0) * motionDelayScale()
  if (delay <= 0) {
    play()
    return noop
  }
  const timer = window.setTimeout(play, delay)
  return () => window.clearTimeout(timer)
}

function motionDelayScale(): number {
  return MOTION_SCALE[motionMode(useSettingsStore.getState().settings)]
}
