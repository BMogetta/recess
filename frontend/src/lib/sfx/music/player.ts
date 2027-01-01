/**
 * Background music playback on the sfx engine's AudioContext.
 *
 * `update(place, volume)` is the only input: the app calls it whenever the
 * player's place (lobby profile or game) or the music volume changes.
 *
 * - A new place crossfades from whatever plays now to the place's first
 *   track (mode logic in modes.ts).
 * - A track that repeats for the whole visit (`loop-one`, `random-loop`) and
 *   is made to loop is looped by the buffer source, sample-exact. Any other
 *   track hands over to the next one (or to itself) with a crossfade that
 *   ends when the track does.
 * - Volume 0 (muted, master or music channel at 0) stops the music within
 *   a fraction of a second; no place fades it out. Nothing is fetched or
 *   decoded while music cannot be heard.
 *
 * Only the tracks being played are decoded, and decoded buffers are not
 * cached (see `decodeUncached`); the file bytes stay in the persistent cache.
 * Music keeps playing in a hidden tab, like every other sound.
 */

import type { ResolvedSettings } from '@/stores/settingsStore'
import { audioContext, decodeUncached } from '../engine'
import { firstCursor, type MusicCursor, nextCursor, type Rng, repeatsOneTrack } from './modes'
import type { MusicPlace } from './places'
import { MUSIC_TRACKS, type MusicTrack, type MusicTrackId } from './tracks'

/** Seconds of a crossfade, between tracks and between places. */
export const CROSSFADE_S = 3
/**
 * Seconds of the crossfade when the place changes (lobby to game and back).
 * Shorter than a track handover: the player just moved, so the new music
 * should be clearly there within a moment.
 */
export const PLACE_CROSSFADE_S = 1
/** Seconds before a handover at which the next track is fetched and decoded. */
const PREPARE_S = 20
/**
 * Level of the music under the music channel. The tracks are mastered near
 * -18 LUFS, which at full channel volume sits on top of the game and UI
 * sounds instead of under them.
 */
export const MUSIC_GAIN = 0.5

/** The music volume from the player's settings: 0 when muted. */
export function musicVolume(
  settings: Pick<ResolvedSettings, 'mute_all' | 'volume_master' | 'volume_music'>,
): number {
  if (settings.mute_all) return 0
  return Math.max(0, settings.volume_master * settings.volume_music)
}

const TRACKS: Readonly<Record<MusicTrackId, MusicTrack>> = MUSIC_TRACKS

/** Seconds of the fade when music is muted or turned down to 0. */
const MUTE_FADE_S = 0.2

interface Voice {
  track: MusicTrackId
  source: AudioBufferSourceNode
  gain: GainNode
  /** Context time at which the source starts. */
  startAt: number
  /** Context time at which the next track takes over; null for a buffer loop. */
  handoverAt: number | null
}

export interface MusicPlayerDeps {
  context: () => AudioContext | null
  decode: (url: string) => Promise<AudioBuffer | null>
  rng?: Rng
}

export class MusicPlayer {
  private place: MusicPlace | null = null
  private cursor: MusicCursor | null = null
  /** The latest voice: playing, or scheduled to take over at a handover. */
  private voice: Voice | null = null
  /** Every voice that is playing or scheduled, so a place change reaches all. */
  private readonly live = new Set<Voice>()
  private bus: GainNode | null = null
  private volume = 0
  // Bumped on every place change; async work for an older place drops out.
  private generation = 0
  private timer: ReturnType<typeof setTimeout> | null = null
  private unlockListening = false
  // Generation whose handover is in progress: the timer and the end of the
  // track can both ask for it while the next track decodes.
  private advancing = -1

  constructor(private readonly deps: MusicPlayerDeps) {}

  /** Sets where the player is and how loud music plays. */
  update(place: MusicPlace | null, volume: number): void {
    this.volume = volume
    const target = volume > 0 ? place : null
    if (this.bus) this.rampBus()
    if (target?.key === this.place?.key) return

    this.generation++
    this.clearTimer()
    // Muted: stop at once. Another place: crossfade into it (PLACE_CROSSFADE_S).
    const fade = volume > 0 ? PLACE_CROSSFADE_S : MUTE_FADE_S
    for (const voice of [...this.live]) this.fadeOut(voice, null, fade)
    this.voice = null
    this.place = target
    this.cursor = null
    if (!target || target.tracks.length === 0) return

    this.cursor = firstCursor(target.mode, target.tracks.length, this.deps.rng)
    void this.startTrack(this.generation, null)
  }

  /** The track audible now, for tests and debugging. */
  currentTrack(): MusicTrackId | null {
    const ctx = this.deps.context()
    if (!ctx) return null
    let audible: Voice | null = null
    for (const voice of this.live) {
      if (voice.startAt <= ctx.currentTime && (!audible || voice.startAt >= audible.startAt)) {
        audible = voice
      }
    }
    return audible?.track ?? null
  }

  private context(): AudioContext | null {
    const ctx = this.deps.context()
    if (ctx && !this.bus) {
      this.bus = ctx.createGain()
      this.bus.gain.value = this.volume * MUSIC_GAIN
      this.bus.connect(ctx.destination)
    }
    return ctx
  }

  private rampBus(): void {
    const ctx = this.deps.context()
    if (!ctx || !this.bus) return
    this.bus.gain.setTargetAtTime(this.volume * MUSIC_GAIN, ctx.currentTime, 0.05)
  }

  /**
   * Decodes the cursor's track and starts it at `startAt` (context time), or
   * now with a fade-in when null. Resolves whether a voice was started.
   */
  private async startTrack(generation: number, startAt: number | null): Promise<boolean> {
    const place = this.place
    const cursor = this.cursor
    if (!place || !cursor) return false
    const id = place.tracks[cursor.index]
    const track = TRACKS[id]
    const buffer = await this.deps.decode(track.file)
    if (generation !== this.generation) return false
    const ctx = this.context()
    if (!ctx || !buffer || !this.bus) return false
    this.unlockOnGesture(ctx)

    const source = ctx.createBufferSource()
    const gain = ctx.createGain()
    source.buffer = buffer
    source.connect(gain).connect(this.bus)

    const t0 = Math.max(ctx.currentTime, startAt ?? 0)
    gain.gain.setValueAtTime(0, t0)
    // A handover (startAt set) fades over the track crossfade; entering a
    // place (startAt null) uses the shorter place crossfade.
    gain.gain.linearRampToValueAtTime(1, t0 + (startAt === null ? PLACE_CROSSFADE_S : CROSSFADE_S))

    const bufferLoop = repeatsOneTrack(place.mode) && track.loopable
    source.loop = bufferLoop
    const handoverAt = bufferLoop ? null : t0 + Math.max(CROSSFADE_S, buffer.duration - CROSSFADE_S)
    const voice: Voice = { track: id, source, gain, startAt: t0, handoverAt }
    // A throttled timer (hidden tab) can miss the handover: the end of the
    // track then starts the next one at once.
    source.onended = () => {
      this.live.delete(voice)
      if (this.voice === voice && generation === this.generation) void this.advance(generation)
    }
    source.start(t0)
    this.live.add(voice)
    this.voice = voice
    if (handoverAt !== null) this.scheduleAt(ctx, handoverAt - PREPARE_S, generation)
    return true
  }

  /** Moves to the next track, crossfading from the current one. */
  private async advance(generation: number): Promise<void> {
    const place = this.place
    if (!place || !this.cursor || generation !== this.generation) return
    if (this.advancing === generation) return
    this.advancing = generation
    const old = this.voice
    this.clearTimer()
    this.cursor = nextCursor(place.mode, place.tracks.length, this.cursor, this.deps.rng)
    let started = false
    try {
      started = await this.startTrack(generation, old?.handoverAt ?? null)
    } finally {
      if (this.advancing === generation) this.advancing = -1
    }
    // When the next track did not start (a failed fetch), the old one plays
    // on: its end tries the track after.
    if (!started || generation !== this.generation) return
    if (old) this.fadeOut(old, old.handoverAt, CROSSFADE_S)
  }

  /**
   * Fades a voice out over `duration` from `from` (or now). A voice that has
   * not started yet is dropped without playing.
   */
  private fadeOut(voice: Voice, from: number | null, duration: number): void {
    const ctx = this.deps.context()
    if (!ctx) return
    const now = ctx.currentTime
    const t0 = Math.max(now, from ?? 0)
    const pending = voice.startAt > now
    voice.source.onended = () => this.live.delete(voice)
    try {
      if (pending) {
        voice.source.stop(now)
        this.live.delete(voice)
        return
      }
      voice.gain.gain.cancelScheduledValues(t0)
      voice.gain.gain.setValueAtTime(voice.gain.gain.value, t0)
      voice.gain.gain.linearRampToValueAtTime(0, t0 + duration)
      voice.source.stop(t0 + duration)
    } catch {
      // Already stopped.
      this.live.delete(voice)
    }
  }

  /**
   * Runs `advance` at context time `at`. Timers run on wall time while the
   * context can be suspended (no user gesture yet), so an early wake-up
   * sleeps again for what is left.
   */
  private scheduleAt(ctx: AudioContext, at: number, generation: number): void {
    this.clearTimer()
    const wait = Math.max(0, at - ctx.currentTime)
    this.timer = setTimeout(() => {
      this.timer = null
      if (generation !== this.generation) return
      if (ctx.currentTime < at - 0.25) this.scheduleAt(ctx, at, generation)
      else void this.advance(generation)
    }, wait * 1000)
  }

  private clearTimer(): void {
    if (this.timer !== null) clearTimeout(this.timer)
    this.timer = null
  }

  /**
   * Browsers keep an AudioContext suspended until a user gesture. A reload
   * on a page with music has none yet, so the first press or key resumes it.
   */
  private unlockOnGesture(ctx: AudioContext): void {
    if (ctx.state !== 'suspended' || this.unlockListening || typeof document === 'undefined') return
    this.unlockListening = true
    const resume = () => {
      document.removeEventListener('pointerdown', resume, true)
      document.removeEventListener('keydown', resume, true)
      this.unlockListening = false
      void ctx.resume()
    }
    document.addEventListener('pointerdown', resume, true)
    document.addEventListener('keydown', resume, true)
  }
}

/** The app's music player. */
export const musicPlayer = new MusicPlayer({
  context: () => audioContext(),
  decode: url => decodeUncached(url),
})
