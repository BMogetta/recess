import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { GAME_RENDERERS, GAME_SOUNDS } from '@/games/registry'
import { rootAccessSounds } from '@/games/rootaccess'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import { CATALOG } from '../catalog'
import { sfx } from '../engine'
import { defineGameSounds, playSound, SESSION_SOUND_EVENTS } from '../gameSounds'
import { cuesOf, playCue } from '../soundMap'
import {
  listenForButtonSounds,
  playUiSound,
  UI_SOUND_CATEGORY,
  UI_SOUND_EVENTS,
  UI_SOUND_PROFILES,
  uiSoundMap,
} from '../uiSounds'

vi.mock('../engine', () => ({ sfx: { play: vi.fn(), preload: vi.fn() } }))

const play = vi.mocked(sfx.play)

function setSettings(overrides: Partial<typeof DEFAULT_SETTINGS>) {
  useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, ...overrides } })
}

beforeEach(() => {
  play.mockClear()
  setSettings({})
})

afterEach(() => {
  vi.useRealTimers()
})

describe('game sound maps', () => {
  it('every game with a renderer has a sound map', () => {
    expect(Object.keys(GAME_SOUNDS).sort()).toEqual(Object.keys(GAME_RENDERERS).sort())
  })

  it.each(Object.entries(GAME_SOUNDS))('%s maps exactly its declared events', (_, game) => {
    expect(game).toBeDefined()
    const { events, map } = game!
    expect(Object.keys(map).sort()).toEqual([...events].sort())
    expect(new Set(events).size).toBe(events.length)
    for (const session of SESSION_SOUND_EVENTS) expect(events).toContain(session)
  })

  it.each(Object.entries(GAME_SOUNDS))('%s only names sounds from the catalog', (_, game) => {
    for (const [event, cue] of Object.entries(game!.map)) {
      expect(cue === null || cue in CATALOG, `${event}: ${cue}`).toBe(true)
    }
  })

  it('keeps the sounds Root Access always played', () => {
    expect(rootAccessSounds.map).toMatchObject({
      start: 'game.start',
      my_turn: 'game.my_turn',
      win: 'game.win',
      lose: 'game.lose',
      tie: 'game.draw',
      deal: 'card.deal',
      draw: 'card.draw',
      play: 'card.play',
      elimination: 'game.elimination',
      token_gain: 'chip.place',
      round_end: 'game.round_end',
    })
  })

  it('puts the card, chip and dice files that have audio to use', () => {
    const used = new Set(Object.values(GAME_SOUNDS).flatMap(g => cuesOf(g!.map)))
    for (const id of [
      'card.play',
      'card.draw',
      'card.deal',
      'card.discard',
      'card.shuffle',
      'card.pack_pull',
      'chip.place',
      'chip.collide',
      'chip.handle',
      'chip.stack',
    ] as const) {
      expect(used.has(id), id).toBe(true)
    }
  })
})

describe('playSound', () => {
  const game = defineGameSounds(['silent', 'pending', 'audible'], {
    start: null,
    my_turn: null,
    timer_warning: null,
    win: null,
    lose: null,
    tie: null,
    silent: null,
    // A slot whose file does not exist yet (empty URL in the catalog).
    pending: 'game.win',
    audible: 'card.play',
  })

  it('is silent, without errors, for an event with no sound', () => {
    expect(() => playSound(game, 'silent')).not.toThrow()
    expect(play).not.toHaveBeenCalled()
  })

  it('is silent when the sound file is missing', () => {
    playSound(game, 'pending')
    expect(play).not.toHaveBeenCalled()
  })

  it('is silent for a game without a map or an unknown event', () => {
    playSound(undefined, 'win')
    playSound(game as never, 'not-an-event' as never)
    expect(play).not.toHaveBeenCalled()
  })

  it('plays an event with a file on the game channel', () => {
    playSound(game, 'audible')
    expect(play).toHaveBeenCalledWith('card.play', { category: 'game' })
  })

  it.each([
    ['normal', false, 350],
    ['fast', false, 175],
  ] as const)('scales a delay by the %s animation speed', (speed, reduce, wait) => {
    vi.useFakeTimers()
    setSettings({ animation_speed: speed, reduce_motion: reduce })
    playSound(game, 'audible', { delayMs: 350 })
    vi.advanceTimersByTime(wait - 1)
    expect(play).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(play).toHaveBeenCalledTimes(1)
  })

  it('plays at once when animations are off', () => {
    vi.useFakeTimers()
    setSettings({ animation_speed: 'none' })
    playSound(game, 'audible', { delayMs: 350 })
    expect(play).toHaveBeenCalledTimes(1)
  })

  it('cancels a delayed sound', () => {
    vi.useFakeTimers()
    const cancel = playSound(game, 'audible', { delayMs: 350 })
    cancel()
    vi.advanceTimersByTime(1000)
    expect(play).not.toHaveBeenCalled()
  })

  it('ignores unknown catalog keys', () => {
    playCue('nope.nothing' as never)
    expect(play).not.toHaveBeenCalled()
  })
})

describe('UI sound profiles', () => {
  it.each(Object.entries(UI_SOUND_PROFILES))('%s covers every UI event', (_, map) => {
    expect(Object.keys(map).sort()).toEqual([...UI_SOUND_EVENTS].sort())
    for (const cue of Object.values(map)) expect(cue === null || cue in CATALOG).toBe(true)
  })

  it('classic keeps the sounds the app had', () => {
    expect(UI_SOUND_PROFILES.classic).toEqual({
      button: 'ui.click',
      chat_receive: 'chat.receive',
      dm_receive: 'notification.dm',
      invite: 'notification.invite',
      match_found: 'queue.match_found',
    })
  })

  it('plays the stored profile with each event keeping its own channel', () => {
    setSettings({ ui_sound_profile: 'tabletop' })
    playUiSound('dm_receive')
    expect(play).toHaveBeenCalledWith('chip.handle', { category: UI_SOUND_CATEGORY.dm_receive })
    expect(UI_SOUND_CATEGORY.dm_receive).toBe('notification')
  })

  it('plays nothing with the off profile', () => {
    setSettings({ ui_sound_profile: 'off' })
    for (const event of UI_SOUND_EVENTS) playUiSound(event)
    expect(play).not.toHaveBeenCalled()
  })

  it('falls back to classic for an unknown stored profile', () => {
    expect(uiSoundMap('loud')).toBe(UI_SOUND_PROFILES.classic)
    expect(uiSoundMap(undefined)).toBe(UI_SOUND_PROFILES.classic)
  })

  it('sounds app buttons, but not disabled ones or any while a game is open', () => {
    setSettings({ ui_sound_profile: 'tabletop' })
    document.body.innerHTML = `
      <button class="btn" id="app">App</button>
      <button class="btn" id="off" disabled>Off</button>
      <button id="plain">Plain</button>
      <div data-game-page id="page"><button class="btn" id="game">Game</button></div>`
    const stop = listenForButtonSounds()
    // A portaled dialog's button lives outside the game page but still counts.
    for (const id of ['off', 'plain', 'game', 'app']) document.getElementById(id)!.click()
    expect(play).not.toHaveBeenCalled()
    document.getElementById('page')!.remove()
    document.getElementById('app')!.click()
    expect(play).toHaveBeenCalledWith('chip.place', { category: 'ui' })
    stop()
    play.mockClear()
    document.getElementById('app')!.click()
    expect(play).not.toHaveBeenCalled()
    document.body.innerHTML = ''
  })
})
