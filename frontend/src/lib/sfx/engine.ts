/**
 * SFX playback engine with persistent Cache API storage.
 *
 * ## How it works
 * 1. `sfx.play('card.play')` is called from a sound map (soundMap.ts).
 * 2. The engine checks the browser Cache API (`tf-sfx-v1`) for the audio.
 *    - Cache hit  → decode + play instantly (no network).
 *    - Cache miss → fetch the URL (a CDN, or same origin for files under
 *      `public/`), store in cache, decode + play.
 *    - No Cache API (insecure context such as plain http on a LAN IP, or a
 *      browser that refuses storage) → plain fetch; the decoded buffer still
 *      lives in the in-session cache below.
 * 3. Volume is resolved from the Zustand store settings:
 *    `volume_master * category_volume` (e.g. volume_sfx for game sounds).
 *    `mute_all` skips every sound; `notify_sound` false skips only the
 *    notification and queue categories; the do-not-disturb window
 *    (lib/quietHours) skips notification sounds.
 *
 * ## Cache lifecycle
 * - Stored in Cache API under the name `tf-sfx-v1`.
 * - Persists until the user clears site data.
 * - Bump the version suffix to bust old caches on breaking changes.
 * - `sfx.preload()` warms the cache in the background without blocking.
 *
 * ## AudioContext
 * Created lazily on first user interaction (Chrome autoplay policy).
 * A single AudioContext is shared for all SFX playback.
 *
 * ## Multi-variant sounds
 * Catalog entries can be a single URL string or an array of URLs.
 * When an array, `play()` picks a random variant with anti-repetition
 * (never the same variant twice in a row for a given key).
 */

import { isQuietHours } from '@/lib/quietHours'
import { useSettingsStore } from '@/stores/settingsStore'
import { CATALOG, type CatalogEntry, type SfxId } from './catalog'

const CACHE_NAME = 'tf-sfx-v1'

// -- Volume category mapping -------------------------------------------------

type VolumeCategory = 'volume_sfx' | 'volume_ui' | 'volume_notifications' | 'volume_music'

/**
 * What a sound is for, which picks its volume channel and gating. By default
 * it is the prefix of the catalog key; a caller that reuses a file for
 * another purpose (a chip sound as a UI click) passes it explicitly.
 */
export type SfxCategory =
  'chat' | 'notification' | 'game' | 'card' | 'chip' | 'dice' | 'die' | 'ui' | 'queue' | 'music'

export interface PlayOptions {
  /** Variant of a multi-variant entry; omitted picks one at random. */
  index?: number
  /** Overrides the category taken from the catalog key. */
  category?: SfxCategory
}

const CATEGORY_MAP: Record<SfxCategory, VolumeCategory> = {
  chat: 'volume_ui',
  notification: 'volume_notifications',
  game: 'volume_sfx',
  card: 'volume_sfx',
  chip: 'volume_sfx',
  dice: 'volume_sfx',
  die: 'volume_sfx',
  ui: 'volume_ui',
  queue: 'volume_notifications',
  music: 'volume_music',
}

// Categories silenced by the "Notification Sound" toggle (`notify_sound`).
const NOTIFY_CATEGORIES = new Set<SfxCategory>(['notification', 'queue'])

function categoryOf(id: SfxId): SfxCategory {
  return (id as string).split('.')[0] as SfxCategory
}

function getCategoryVolume(category: SfxCategory): VolumeCategory {
  return CATEGORY_MAP[category] ?? 'volume_sfx'
}

// -- Lazy AudioContext -------------------------------------------------------

let ctx: AudioContext | null = null

/** Web Audio exists (missing in very old browsers and in jsdom tests). */
function hasWebAudio(): boolean {
  return typeof AudioContext !== 'undefined'
}

function getContext(): AudioContext {
  if (!ctx) ctx = new AudioContext()
  // Resume if suspended (Chrome autoplay policy).
  if (ctx.state === 'suspended') ctx.resume()
  return ctx
}

// -- Decoded buffer cache (in-session) ---------------------------------------
// Avoids re-decoding the same file within a session. The raw bytes live in
// Cache API (persistent); decoded AudioBuffers live here (session-only).

const bufferCache = new Map<string, AudioBuffer>()

// -- Anti-repetition state ---------------------------------------------------
// Tracks the last-played variant index per key to avoid consecutive repeats.

const lastPlayed = new Map<string, number>()

// -- URL resolution ----------------------------------------------------------

/**
 * Resolve the actual URL for a catalog entry.
 * - string entry → return it directly (index ignored).
 * - array entry + index → return that index (clamped to valid range).
 * - array entry + no index → return undefined (caller should pick randomly).
 * - empty string or empty array → return null.
 */
function resolveUrl(id: SfxId, index?: number): string | null {
  const entry = CATALOG[id] as CatalogEntry

  if (typeof entry === 'string') {
    return entry || null
  }

  // Array entry
  const arr = entry
  if (arr.length === 0) return null

  if (index !== undefined) {
    const clamped = Math.max(0, Math.min(index, arr.length - 1))
    return arr[clamped] || null
  }

  // No index provided — pick random with anti-repetition
  if (arr.length === 1) return arr[0] || null

  const last = lastPlayed.get(id)
  let pick: number

  if (last === undefined || arr.length === 2) {
    // With 2 items: alternate. First call: random.
    if (last === undefined) {
      pick = Math.floor(Math.random() * arr.length)
    } else {
      // 2 items → pick the other one
      pick = last === 0 ? 1 : 0
    }
  } else {
    // 3+ items: random excluding last
    const candidates = Array.from({ length: arr.length }, (_, i) => i).filter(i => i !== last)
    pick = candidates[Math.floor(Math.random() * candidates.length)]
  }

  lastPlayed.set(id, pick)
  return arr[pick] || null
}

/** Get all URLs for a catalog entry (for preloading). */
function allUrls(id: SfxId): string[] {
  const entry = CATALOG[id] as CatalogEntry
  if (typeof entry === 'string') {
    return entry ? [entry] : []
  }
  return entry.filter(u => u.length > 0) as string[]
}

// -- Core --------------------------------------------------------------------

/** The persistent cache, or null where the Cache API is missing or refused. */
async function openCache(): Promise<Cache | null> {
  // `caches` only exists in secure contexts (https, localhost).
  if (typeof caches === 'undefined') return null
  try {
    return await caches.open(CACHE_NAME)
  } catch {
    return null
  }
}

async function fetchAndCache(url: string): Promise<Response> {
  const cache = await openCache()
  const cached = await cache?.match(url).catch(() => undefined)
  if (cached) return cached

  const res = await fetch(url, { mode: 'cors' })
  // A text body (an HTML fallback page for a missing file) is never audio;
  // caching it would keep the sound silent until site data is cleared.
  const isText = (res.headers.get('content-type') ?? '').startsWith('text/')
  if (res.ok && !isText && cache) {
    // Clone before consuming — one copy for cache, one for caller. A failed
    // write (quota) must not stop this playback.
    await cache.put(url, res.clone()).catch(() => {})
  }
  return res
}

async function getBuffer(url: string): Promise<AudioBuffer | null> {
  if (!url) return null

  const existing = bufferCache.get(url)
  if (existing) return existing

  const res = await fetchAndCache(url)
  if (!res.ok) return null

  const audioCtx = getContext()
  const arrayBuf = await res.arrayBuffer()
  const decoded = await audioCtx.decodeAudioData(arrayBuf)
  bufferCache.set(url, decoded)
  return decoded
}

// -- Public API --------------------------------------------------------------

/**
 * Play a sound by catalog key. Non-blocking, never throws.
 * Respects mute_all, notify_sound (notification and queue sounds only), the
 * do-not-disturb window (notification sounds only) and per-category volume
 * settings.
 *
 * For multi-variant entries (arrays), pass `index` to select a specific
 * variant, or omit it for random selection with anti-repetition. Pass
 * `category` when the file plays for another purpose than its key says.
 */
function play(id: SfxId, options: PlayOptions = {}): void {
  const settings = useSettingsStore.getState().settings
  const category = options.category ?? categoryOf(id)

  if (settings.mute_all) return
  if (!settings.notify_sound && NOTIFY_CATEGORIES.has(category)) return
  // Queue sounds (a match found) answer the player's own action, so do not
  // disturb leaves them on.
  if (category === 'notification' && isQuietHours(settings)) return

  const masterVol = settings.volume_master
  const categoryVol = settings[getCategoryVolume(category)]
  const finalVol = masterVol * categoryVol
  if (finalVol <= 0) return

  // Without Web Audio nothing can play, so do not fetch the file either.
  if (!hasWebAudio()) return

  const url = resolveUrl(id, options.index)
  if (!url) return

  // Fire-and-forget — playback errors are silently ignored.
  getBuffer(url)
    .then(buffer => {
      if (!buffer) return
      const audioCtx = getContext()
      const source = audioCtx.createBufferSource()
      const gain = audioCtx.createGain()
      gain.gain.value = finalVol
      source.buffer = buffer
      source.connect(gain).connect(audioCtx.destination)
      source.start()
    })
    .catch(() => {})
}

/**
 * Preload one or more sounds into Cache API + decode buffer.
 * Call during idle time (e.g. after login) to warm the cache.
 * Non-blocking, never throws. Preloads all variants for array entries.
 */
function preload(...ids: SfxId[]): void {
  if (!hasWebAudio()) return
  for (const id of ids) {
    for (const url of allUrls(id)) {
      getBuffer(url).catch(() => {})
    }
  }
}

/**
 * Preload every sound in the catalog. Useful on first login
 * to warm the cache in the background.
 */
function preloadAll(): void {
  const ids = (Object.keys(CATALOG) as SfxId[]).filter(k => allUrls(k).length > 0)
  preload(...ids)
}

/**
 * Delete the entire SFX cache. Useful for cache-busting on version change
 * or exposing a "clear cache" option in settings.
 */
async function clearCache(): Promise<void> {
  bufferCache.clear()
  if (typeof caches !== 'undefined') await caches.delete(CACHE_NAME)
}

// -- Music support -----------------------------------------------------------
// The music player (music/player.ts) schedules its own sources for loops and
// crossfades, on the same AudioContext and persistent cache as every sound.

/** The shared AudioContext, or null where the browser has no Web Audio. */
export function audioContext(): AudioContext | null {
  return hasWebAudio() ? getContext() : null
}

/**
 * Fetches a file through the persistent cache and decodes it, without
 * keeping the decoded buffer: a decoded music track takes tens of megabytes,
 * so the music player holds at most the two it is crossfading. Resolves null
 * for a missing file or one that does not decode.
 */
export async function decodeUncached(url: string): Promise<AudioBuffer | null> {
  const audioCtx = audioContext()
  if (!audioCtx) return null
  try {
    const res = await fetchAndCache(url)
    if (!res.ok) return null
    return await audioCtx.decodeAudioData(await res.arrayBuffer())
  } catch {
    return null
  }
}

export const sfx = { play, preload, preloadAll, clearCache } as const
