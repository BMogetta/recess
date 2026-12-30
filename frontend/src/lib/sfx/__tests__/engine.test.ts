import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import { sfx } from '../engine'

vi.mock('../catalog', () => ({
  CATALOG: {
    'card.play': 'https://cdn.test/card.mp3',
    'chat.receive': 'https://cdn.test/chat.mp3',
    'notification.dm': 'https://cdn.test/dm.mp3',
    'queue.match_found': 'https://cdn.test/match.mp3',
  },
}))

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
    arrayBuffer: async () => new ArrayBuffer(8),
    clone() {
      return this
    },
  }
}

function setSettings(overrides: Partial<typeof DEFAULT_SETTINGS>) {
  useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, ...overrides } })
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

  it('keeps decoded sounds in memory, so a replay does not fetch again', async () => {
    vi.stubGlobal('caches', undefined)
    sfx.play('card.play')
    await vi.waitFor(() => expect(start).toHaveBeenCalledTimes(1))
    sfx.play('card.play')
    await vi.waitFor(() => expect(start).toHaveBeenCalledTimes(2))
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
})
