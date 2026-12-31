import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import type { SfxId } from '../catalog'
import { sfx } from '../engine'

vi.mock('../catalog', () => ({
  CATALOG: {
    'card.play': 'https://cdn.test/card.mp3',
    'chat.receive': 'https://cdn.test/chat.mp3',
    'notification.dm': 'https://cdn.test/dm.mp3',
    'queue.match_found': 'https://cdn.test/match.mp3',
    'ui.classic.button': '/sfx/ui/i-click-001.mp3',
  },
}))

// Keys whose prefix is the category under test; the real catalog has none.
const CHAT = 'chat.receive' as SfxId
const DM = 'notification.dm' as SfxId
const MATCH = 'queue.match_found' as SfxId

const start = vi.fn()
const fetchMock = vi.fn()

class FakeAudioContext {
  state = 'running'
  destination = {}
  resume = vi.fn()
  decodeAudioData = vi.fn(async () => ({}) as AudioBuffer)
  createBufferSource() {
    return { buffer: null, connect: (node: unknown) => node, start }
  }
  createGain() {
    return { gain: { value: 0 }, connect: vi.fn() }
  }
}

function okResponse() {
  return {
    ok: true,
    headers: new Headers({ 'content-type': 'audio/mpeg' }),
    arrayBuffer: async () => new ArrayBuffer(8),
    clone() {
      return this
    },
  }
}

function setSettings(overrides: Partial<typeof DEFAULT_SETTINGS>) {
  useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, ...overrides } })
}

/** Lets fire-and-forget playback promises settle. */
async function flush() {
  for (let i = 0; i < 10; i++) await Promise.resolve()
}

beforeEach(() => {
  start.mockClear()
  fetchMock.mockReset().mockImplementation(async () => okResponse())
  vi.stubGlobal('AudioContext', FakeAudioContext)
  vi.stubGlobal('fetch', fetchMock)
  setSettings({})
})

afterEach(async () => {
  await sfx.clearCache()
  vi.unstubAllGlobals()
})

describe('sfx engine without the Cache API', () => {
  it('plays over plain http, where `caches` does not exist', async () => {
    vi.stubGlobal('caches', undefined)
    sfx.play('card.play')
    await vi.waitFor(() => expect(start).toHaveBeenCalledTimes(1))
    expect(fetchMock).toHaveBeenCalledWith('https://cdn.test/card.mp3', { mode: 'cors' })
  })

  it('plays when the browser refuses to open the cache', async () => {
    vi.stubGlobal('caches', {
      open: vi.fn().mockRejectedValue(new DOMException('denied', 'SecurityError')),
      delete: vi.fn().mockResolvedValue(true),
    })
    sfx.play('card.play')
    await vi.waitFor(() => expect(start).toHaveBeenCalledTimes(1))
  })

  it('plays when reading or writing the cache fails', async () => {
    const put = vi.fn().mockRejectedValue(new DOMException('full', 'QuotaExceededError'))
    vi.stubGlobal('caches', {
      open: vi.fn().mockResolvedValue({
        match: vi.fn().mockRejectedValue(new Error('broken cache')),
        put,
      }),
      delete: vi.fn().mockResolvedValue(true),
    })
    sfx.play('card.play')
    await vi.waitFor(() => expect(start).toHaveBeenCalledTimes(1))
    expect(put).toHaveBeenCalled()
  })

  it('fetches and caches a self-hosted file by its same-origin URL', async () => {
    const put = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('caches', {
      open: vi.fn().mockResolvedValue({ match: vi.fn().mockResolvedValue(undefined), put }),
      delete: vi.fn().mockResolvedValue(true),
    })
    sfx.play('ui.classic.button')
    await vi.waitFor(() => expect(start).toHaveBeenCalledTimes(1))
    expect(fetchMock).toHaveBeenCalledWith('/sfx/ui/i-click-001.mp3', { mode: 'cors' })
    expect(put).toHaveBeenCalledWith('/sfx/ui/i-click-001.mp3', expect.anything())
  })

  it('never caches a text page served in place of a missing file', async () => {
    const put = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('caches', {
      open: vi.fn().mockResolvedValue({ match: vi.fn().mockResolvedValue(undefined), put }),
      delete: vi.fn().mockResolvedValue(true),
    })
    fetchMock.mockImplementation(async () => ({
      ...okResponse(),
      headers: new Headers({ 'content-type': 'text/html' }),
    }))
    sfx.play('ui.classic.button')
    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
    await flush()
    expect(put).not.toHaveBeenCalled()
  })

  it('keeps decoded sounds in memory, so a replay does not fetch again', async () => {
    vi.stubGlobal('caches', undefined)
    sfx.play('card.play')
    await vi.waitFor(() => expect(start).toHaveBeenCalledTimes(1))
    sfx.play('card.play')
    await vi.waitFor(() => expect(start).toHaveBeenCalledTimes(2))
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
})

describe('sfx engine settings', () => {
  beforeEach(() => vi.stubGlobal('caches', undefined))

  it('keeps game and chat sounds when notification sounds are off', async () => {
    setSettings({ notify_sound: false })
    sfx.play('card.play')
    sfx.play(CHAT)
    await vi.waitFor(() => expect(start).toHaveBeenCalledTimes(2))
  })

  it('silences notification and queue sounds when notification sounds are off', async () => {
    setSettings({ notify_sound: false })
    sfx.play(DM)
    sfx.play(MATCH)
    await flush()
    expect(fetchMock).not.toHaveBeenCalled()
    expect(start).not.toHaveBeenCalled()
  })

  it('plays notification sounds when the toggle is on', async () => {
    setSettings({ notify_sound: true })
    sfx.play(DM)
    await vi.waitFor(() => expect(start).toHaveBeenCalledTimes(1))
  })

  it('silences notification sounds, and only those, during do not disturb', async () => {
    // A window that covers the whole day except the minute after it ends.
    const now = new Date()
    const hhmm = (d: Date) =>
      `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
    setSettings({
      dnd_enabled: true,
      dnd_start: hhmm(now),
      dnd_end: hhmm(new Date(now.getTime() - 60_000)),
      time_zone: '',
    })
    sfx.play(DM)
    sfx.play(MATCH)
    sfx.play('card.play')
    await vi.waitFor(() => expect(start).toHaveBeenCalledTimes(2))
    await flush()
    expect(start).toHaveBeenCalledTimes(2)
    expect(fetchMock).not.toHaveBeenCalledWith('https://cdn.test/dm.mp3', { mode: 'cors' })
  })

  it('silences every category with mute all', async () => {
    setSettings({ mute_all: true, notify_sound: true })
    sfx.play('card.play')
    sfx.play(DM)
    await flush()
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('gates a file by the category the caller gives, not its key', async () => {
    // A card file used as a notification sound follows the notification rules.
    setSettings({ notify_sound: false })
    sfx.play('card.play', { category: 'notification' })
    await flush()
    expect(fetchMock).not.toHaveBeenCalled()
    setSettings({ volume_sfx: 0 })
    sfx.play('card.play', { category: 'ui' })
    await vi.waitFor(() => expect(start).toHaveBeenCalledTimes(1))
  })

  it('fetches nothing where Web Audio is missing', async () => {
    vi.stubGlobal('AudioContext', undefined)
    sfx.play('card.play')
    sfx.preload('card.play')
    await flush()
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('skips a category whose volume is zero', async () => {
    setSettings({ volume_sfx: 0 })
    sfx.play('card.play')
    await flush()
    expect(fetchMock).not.toHaveBeenCalled()
  })
})
