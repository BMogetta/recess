import { readdirSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { GAME_RENDERERS } from '@/games/registry'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { playerSettingMapSchema } from '@/lib/schema-generated.zod'
import en from '@/locales/en.json' with { type: 'json' }
import es from '@/locales/es.json' with { type: 'json' }
import { useSettingsStore } from '@/stores/settingsStore'
import { firstCursor, type MusicCursor, type MusicMode, nextCursor } from '../music/modes'
import {
  currentMusicPlace,
  GAME_MUSIC,
  LOBBY_MUSIC_OFF,
  LOBBY_MUSIC_PROFILES,
  lobbyMusicPlace,
  type MusicPlace,
  normalizeLobbyMusic,
} from '../music/places'
import {
  CROSSFADE_S,
  MUSIC_GAIN,
  MusicPlayer,
  musicVolume,
  PLACE_CROSSFADE_S,
} from '../music/player'
import { MUSIC_TRACKS, type MusicLicence, type MusicTrack } from '../music/tracks'
import { GAME_MUSIC_GRACE_MS, useGameMusic, useMusicGameStore } from '../music/useMusic'

const TRACKS: Record<string, MusicTrack> = MUSIC_TRACKS
const REPO = resolve(__dirname, '../../../../..')

/** Track indices a mode plays over `steps` handovers. */
function play(mode: MusicMode, count: number, steps: number, rng = Math.random): number[] {
  let cursor: MusicCursor = firstCursor(mode, count, rng)
  const out = [cursor.index]
  for (let i = 0; i < steps; i++) {
    cursor = nextCursor(mode, count, cursor, rng)
    out.push(cursor.index)
  }
  return out
}

describe('music modes', () => {
  it('loop-one always plays the first track', () => {
    expect(new Set(play('loop-one', 4, 20))).toEqual(new Set([0]))
  })

  it('random-loop stays on the track it picked on entering', () => {
    const picks = new Set<number>()
    for (let visit = 0; visit < 50; visit++) {
      const visitTracks = new Set(play('random-loop', 3, 20))
      expect(visitTracks.size).toBe(1)
      picks.add([...visitTracks][0])
    }
    // Different visits pick different tracks.
    expect(picks.size).toBeGreaterThan(1)
  })

  it('random-loop picks every track with a deterministic rng', () => {
    expect(firstCursor('random-loop', 3, () => 0).index).toBe(0)
    expect(firstCursor('random-loop', 3, () => 0.5).index).toBe(1)
    expect(firstCursor('random-loop', 3, () => 0.999).index).toBe(2)
  })

  it('ordered plays the list in order and wraps to the first track', () => {
    expect(play('ordered', 3, 7)).toEqual([0, 1, 2, 0, 1, 2, 0, 1])
  })

  it('shuffle never plays the same track twice in a row, across rounds too', () => {
    for (const count of [2, 3, 4]) {
      const played = play('shuffle', count, 2000)
      for (let i = 1; i < played.length; i++) expect(played[i]).not.toBe(played[i - 1])
    }
  })

  it('shuffle plays every track once per round', () => {
    const played = play('shuffle', 4, 39)
    for (let round = 0; round < 10; round++) {
      expect(new Set(played.slice(round * 4, round * 4 + 4)).size).toBe(4)
    }
  })

  it('shuffle with one track keeps playing it', () => {
    expect(new Set(play('shuffle', 1, 5))).toEqual(new Set([0]))
  })
})

describe('lobby music setting', () => {
  it('maps each profile id to its place and off to none', () => {
    expect(lobbyMusicPlace('tavern')?.key).toBe('lobby:tavern')
    expect(lobbyMusicPlace('lounge')?.key).toBe('lobby:lounge')
    expect(lobbyMusicPlace('retro')?.key).toBe('lobby:retro')
    expect(lobbyMusicPlace('nature')?.key).toBe('lobby:nature')
    expect(lobbyMusicPlace(LOBBY_MUSIC_OFF)).toBeNull()
  })

  it('plays the default profile for a value this build does not know', () => {
    expect(normalizeLobbyMusic('disco')).toBe(LOBBY_MUSIC_PROFILES[0].id)
    expect(normalizeLobbyMusic(undefined)).toBe(LOBBY_MUSIC_PROFILES[0].id)
    expect(lobbyMusicPlace('disco')).toBe(LOBBY_MUSIC_PROFILES[0])
  })

  it('defaults to Tavern, the first profile', () => {
    expect(DEFAULT_SETTINGS.lobby_music).toBe('tavern')
    expect(LOBBY_MUSIC_PROFILES[0].id).toBe('tavern')
  })

  it('normalizes an unknown cached value in the settings store', () => {
    useSettingsStore.getState().setSettings({ ...DEFAULT_SETTINGS, lobby_music: 'disco' as never })
    expect(useSettingsStore.getState().settings.lobby_music).toBe('tavern')
    useSettingsStore.getState().setSettings({ ...DEFAULT_SETTINGS, lobby_music: 'off' })
    expect(useSettingsStore.getState().settings.lobby_music).toBe('off')
    useSettingsStore.getState().setSettings({ ...DEFAULT_SETTINGS })
  })

  it('plays the game music on a game page and the lobby profile elsewhere', () => {
    const base = { signedIn: true, gameId: null, lobbyMusic: 'lounge' }
    expect(currentMusicPlace(base)?.key).toBe('lobby:lounge')
    expect(currentMusicPlace({ ...base, gameId: 'borderwatch' })?.key).toBe('game:borderwatch')
    // Game music is fixed per game: the lobby setting does not turn it off.
    expect(currentMusicPlace({ ...base, lobbyMusic: 'off', gameId: 'tictactoe' })?.key).toBe(
      'game:tictactoe',
    )
    expect(currentMusicPlace({ ...base, lobbyMusic: 'off' })).toBeNull()
    expect(currentMusicPlace({ ...base, signedIn: false })).toBeNull()
    expect(currentMusicPlace({ ...base, gameId: 'unknown-game' })).toBeNull()
  })

  it('reads the music volume from master and music channel, silent when muted', () => {
    const s = { mute_all: false, volume_master: 0.5, volume_music: 0.8 }
    expect(musicVolume(s)).toBeCloseTo(0.4)
    expect(musicVolume({ ...s, mute_all: true })).toBe(0)
    expect(musicVolume({ ...s, volume_music: 0 })).toBe(0)
  })
})

describe('music profile coverage', () => {
  const places: MusicPlace[] = [...LOBBY_MUSIC_PROFILES, ...Object.values(GAME_MUSIC)]

  it('gives every game its music', () => {
    expect(Object.keys(GAME_MUSIC).sort()).toEqual(Object.keys(GAME_RENDERERS).sort())
  })

  it('lists exactly the lobby_music values of the settings schema', () => {
    const schemaValues = playerSettingMapSchema.shape.lobby_music.unwrap().options
    expect([...LOBBY_MUSIC_PROFILES.map(p => p.id), LOBBY_MUSIC_OFF].sort()).toEqual(
      [...schemaValues].sort(),
    )
  })

  it('names every lobby profile in every locale', () => {
    const labels = (locale: typeof en, key: string) =>
      (locale.settings as Record<string, unknown>)[key.replace('settings.', '')]
    for (const profile of LOBBY_MUSIC_PROFILES) {
      expect(labels(en, profile.labelKey)).toEqual(expect.any(String))
      expect(labels(es, profile.labelKey)).toEqual(expect.any(String))
    }
  })

  it('has unique place keys and only known tracks in every place', () => {
    expect(new Set(places.map(p => p.key)).size).toBe(places.length)
    for (const place of places) {
      expect(place.tracks.length).toBeGreaterThan(0)
      for (const id of place.tracks) expect(TRACKS[id], `${place.key}: ${id}`).toBeDefined()
    }
  })

  it('ships exactly the catalog files under public/sfx/music', () => {
    const dir = resolve(REPO, 'frontend/public/sfx/music')
    const shipped = readdirSync(dir).filter(f => f.endsWith('.ogg'))
    const files = Object.values(TRACKS).map(t => t.file.replace('/sfx/music/', ''))
    expect(shipped.sort()).toEqual([...files].sort())
    expect(new Set(files).size).toBe(files.length)
  })

  it('credits every CC BY track with its exact line in the credits doc and README', () => {
    const credits = readFileSync(resolve(REPO, 'docs/credits.md'), 'utf8')
    const readme = readFileSync(resolve(REPO, 'README.md'), 'utf8')
    const licence = readFileSync(resolve(REPO, 'frontend/public/sfx/music/LICENSE.txt'), 'utf8')
    const ccBy: Partial<Record<MusicLicence, RegExp>> = {
      'cc-by-3.0': /licensed under CC BY 3\.0/,
      'cc-by-4.0': /licensed under CC BY 4\.0/,
    }
    for (const [id, track] of Object.entries(TRACKS)) {
      const line = ccBy[track.licence]
      if (!line) continue
      expect(track.credit, id).toMatch(line)
      const credit = track.credit ?? ''
      expect(credits, id).toContain(credit)
      expect(readme, id).toContain(credit)
      expect(licence, id).toContain(credit)
    }
  })
})

// -- Player -------------------------------------------------------------------

interface FakeSource {
  buffer: { duration: number } | null
  loop: boolean
  onended: (() => void) | null
  start: ReturnType<typeof vi.fn>
  stop: ReturnType<typeof vi.fn>
  connect: (node: unknown) => unknown
}

function fakeParam() {
  return {
    value: 0,
    setValueAtTime: vi.fn(),
    linearRampToValueAtTime: vi.fn(),
    setTargetAtTime: vi.fn(),
    cancelScheduledValues: vi.fn(),
  }
}

class FakeContext {
  state = 'running'
  currentTime = 0
  destination = {}
  sources: FakeSource[] = []
  resume = vi.fn(async () => {})
  createBufferSource(): FakeSource {
    const source: FakeSource = {
      buffer: null,
      loop: false,
      onended: null,
      start: vi.fn(),
      stop: vi.fn(),
      connect: node => node,
    }
    this.sources.push(source)
    return source
  }
  gains: { gain: ReturnType<typeof fakeParam> }[] = []
  createGain() {
    const node = { gain: fakeParam(), connect: (n: unknown) => n }
    this.gains.push(node)
    return node
  }
}

const LOOP_PLACE: MusicPlace = {
  key: 'test:loop',
  mode: 'random-loop',
  tracks: ['the-bards-tale'],
}
const SHUFFLE_PLACE: MusicPlace = {
  key: 'test:shuffle',
  mode: 'shuffle',
  tracks: ['midnight-tale', 'the-old-tower-inn'],
}

async function flush() {
  for (let i = 0; i < 10; i++) await Promise.resolve()
}

describe('music player', () => {
  let ctx: FakeContext
  let decode: ReturnType<typeof vi.fn>
  let player: MusicPlayer

  beforeEach(() => {
    vi.useFakeTimers()
    ctx = new FakeContext()
    decode = vi.fn(async () => ({ duration: 60 }) as AudioBuffer)
    player = new MusicPlayer({
      context: () => ctx as unknown as AudioContext,
      decode: decode as unknown as (url: string) => Promise<AudioBuffer | null>,
      rng: () => 0,
    })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('loops a loop track of a one-track mode with the buffer source', async () => {
    player.update(LOOP_PLACE, 1)
    await flush()
    expect(ctx.sources).toHaveLength(1)
    expect(ctx.sources[0].loop).toBe(true)
    expect(ctx.sources[0].start).toHaveBeenCalledWith(0)
    expect(player.currentTrack()).toBe('the-bards-tale')
  })

  it('fades a track in over the track crossfade on a handover', async () => {
    player.update(SHUFFLE_PLACE, 1)
    await flush()
    ctx.currentTime = 40
    vi.runOnlyPendingTimers()
    await flush()
    // gains[0] is the bus, then one gain per voice.
    const next = ctx.gains[2].gain
    const start = 60 - CROSSFADE_S
    expect(next.linearRampToValueAtTime).toHaveBeenCalledWith(1, start + CROSSFADE_S)
  })

  it('fades a track in over the shorter place crossfade on a place change', async () => {
    player.update(LOOP_PLACE, 1)
    await flush()
    ctx.currentTime = 10
    player.update(SHUFFLE_PLACE, 1)
    await flush()
    const next = ctx.gains[2].gain
    expect(next.linearRampToValueAtTime).toHaveBeenCalledWith(1, 10 + PLACE_CROSSFADE_S)
    expect(PLACE_CROSSFADE_S).not.toBe(CROSSFADE_S)
  })

  it('crossfades into the next track when the current one ends', async () => {
    player.update(SHUFFLE_PLACE, 1)
    await flush()
    expect(ctx.sources[0].loop).toBe(false)
    const first = player.currentTrack()

    // The handover is prepared ahead of the crossfade.
    ctx.currentTime = 40
    vi.runOnlyPendingTimers()
    await flush()
    expect(ctx.sources).toHaveLength(2)
    // The next track starts where the first one begins to fade out.
    expect(ctx.sources[1].start).toHaveBeenCalledWith(60 - CROSSFADE_S)
    expect(ctx.sources[0].stop).toHaveBeenCalledWith(60)
    expect(player.currentTrack()).toBe(first)
    ctx.currentTime = 58
    expect(player.currentTrack()).not.toBe(first)
  })

  it('leaves no old track behind on a place change while a handover is prepared', async () => {
    player.update(SHUFFLE_PLACE, 1)
    await flush()
    ctx.currentTime = 40
    vi.runOnlyPendingTimers()
    await flush()
    expect(ctx.sources).toHaveLength(2)

    player.update(LOOP_PLACE, 1)
    await flush()
    // The playing track fades from now; the prepared one never plays.
    expect(ctx.sources[0].stop).toHaveBeenLastCalledWith(40 + PLACE_CROSSFADE_S)
    expect(ctx.sources[1].stop).toHaveBeenLastCalledWith(40)
    expect(ctx.sources).toHaveLength(3)
    expect(ctx.sources[2].start).toHaveBeenCalledWith(40)
  })

  it('keeps the current track when the next one does not decode', async () => {
    player.update(SHUFFLE_PLACE, 1)
    await flush()
    decode.mockResolvedValueOnce(null)
    ctx.currentTime = 40
    vi.runOnlyPendingTimers()
    await flush()
    expect(ctx.sources).toHaveLength(1)
    expect(ctx.sources[0].stop).not.toHaveBeenCalled()
    // Its end tries the next track.
    ctx.currentTime = 60
    ctx.sources[0].onended?.()
    await flush()
    expect(ctx.sources).toHaveLength(2)
    expect(ctx.sources[1].start).toHaveBeenCalledWith(60)
  })

  it('does not restart when the place stays the same', async () => {
    player.update(LOOP_PLACE, 1)
    await flush()
    player.update(LOOP_PLACE, 0.5)
    await flush()
    expect(ctx.sources).toHaveLength(1)
  })

  it('crossfades on a place change', async () => {
    player.update(LOOP_PLACE, 1)
    await flush()
    ctx.currentTime = 10
    player.update(SHUFFLE_PLACE, 1)
    await flush()
    expect(ctx.sources[0].stop).toHaveBeenCalledWith(10 + PLACE_CROSSFADE_S)
    expect(ctx.sources).toHaveLength(2)
    expect(ctx.sources[1].start).toHaveBeenCalledWith(10)
  })

  it('stops and decodes nothing while the volume is 0', async () => {
    player.update(LOOP_PLACE, 1)
    await flush()
    player.update(LOOP_PLACE, 0)
    await flush()
    // Muting cuts the music within a fraction of a second.
    expect(ctx.sources[0].stop).toHaveBeenCalledWith(0.2)

    decode.mockClear()
    player.update(SHUFFLE_PLACE, 0)
    await flush()
    expect(decode).not.toHaveBeenCalled()
  })

  it('applies the music volume under the music gain', async () => {
    const gains: ReturnType<typeof fakeParam>[] = []
    const createGain = ctx.createGain.bind(ctx)
    ctx.createGain = () => {
      const node = createGain()
      gains.push(node.gain)
      return node
    }
    player.update(LOOP_PLACE, 0.6)
    await flush()
    // The first gain node is the music bus.
    expect(gains[0].value).toBeCloseTo(0.6 * MUSIC_GAIN)
    player.update(LOOP_PLACE, 0.2)
    expect(gains[0].setTargetAtTime).toHaveBeenLastCalledWith(0.2 * MUSIC_GAIN, 0, 0.05)
  })

  it('plays nothing for a file that does not decode', async () => {
    decode.mockResolvedValue(null)
    player.update(LOOP_PLACE, 1)
    await flush()
    expect(ctx.sources).toHaveLength(0)
  })
})

describe('game music claim', () => {
  afterEach(() => {
    vi.useRealTimers()
    window.history.pushState({}, '', '/')
    useMusicGameStore.setState({ gameId: null })
  })

  it('keeps the game music through a rematch remount and clears it after leaving', () => {
    vi.useFakeTimers()
    window.history.pushState({}, '', '/game/one')
    const first = renderHook(() => useGameMusic('borderwatch'))
    expect(useMusicGameStore.getState().gameId).toBe('borderwatch')

    // Rematch: the route remounts and the new session loads.
    first.unmount()
    const loading = renderHook(({ id }) => useGameMusic(id), {
      initialProps: { id: undefined as string | undefined },
    })
    expect(useMusicGameStore.getState().gameId).toBe('borderwatch')
    loading.rerender({ id: 'borderwatch' })
    vi.advanceTimersByTime(GAME_MUSIC_GRACE_MS)
    expect(useMusicGameStore.getState().gameId).toBe('borderwatch')

    // Leaving the game for the lobby: released at once, no grace.
    window.history.pushState({}, '', '/')
    loading.unmount()
    expect(useMusicGameStore.getState().gameId).toBeNull()
  })

  it('switches the lobby music in within a place crossfade after leaving a game', async () => {
    vi.useFakeTimers()
    window.history.pushState({}, '', '/game/one')
    const hook = renderHook(() => useGameMusic('borderwatch'))
    const game = currentMusicPlace({
      signedIn: true,
      gameId: useMusicGameStore.getState().gameId,
      lobbyMusic: 'tavern',
    })
    expect(game?.key).toBe('game:borderwatch')
    window.history.pushState({}, '', '/')
    hook.unmount()
    const lobby = currentMusicPlace({
      signedIn: true,
      gameId: useMusicGameStore.getState().gameId,
      lobbyMusic: 'tavern',
    })
    expect(lobby?.key).toBe('lobby:tavern')
  })

  it('keeps the grace when the next page is the room of a rematch', () => {
    vi.useFakeTimers()
    window.history.pushState({}, '', '/game/one')
    const hook = renderHook(() => useGameMusic('borderwatch'))
    window.history.pushState({}, '', '/rooms/room-2')
    hook.unmount()
    expect(useMusicGameStore.getState().gameId).toBe('borderwatch')
    vi.advanceTimersByTime(GAME_MUSIC_GRACE_MS)
    expect(useMusicGameStore.getState().gameId).toBeNull()
  })
})
