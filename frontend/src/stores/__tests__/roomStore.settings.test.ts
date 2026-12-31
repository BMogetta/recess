import { beforeEach, describe, expect, it } from 'vitest'
import type { RoomView } from '@/lib/api'
import { useRoomStore } from '@/stores/roomStore'

function viewWith(settings: Record<string, string>): RoomView {
  return {
    room: { id: 'room-1' } as RoomView['room'],
    players: [],
    settings,
  }
}

beforeEach(() => {
  useRoomStore.setState({ view: null, settings: {}, settingRevs: {} })
})

describe('applyView', () => {
  it('replaces the settings with the fetched ones when nothing changed meanwhile', () => {
    useRoomStore.getState().updateSetting('room_visibility', 'private')
    const startedAt = useRoomStore.getState().settingsRev

    useRoomStore
      .getState()
      .applyView(viewWith({ room_visibility: 'public', allow_spectators: 'no' }), startedAt)

    expect(useRoomStore.getState().settings).toEqual({
      room_visibility: 'public',
      allow_spectators: 'no',
    })
  })

  it('keeps a setting updated while the fetch was in flight', () => {
    const startedAt = useRoomStore.getState().settingsRev
    // setting_updated arrives before the response that was read earlier.
    useRoomStore.getState().updateSetting('room_visibility', 'private')

    useRoomStore
      .getState()
      .applyView(viewWith({ room_visibility: 'public', allow_spectators: 'no' }), startedAt)

    const s = useRoomStore.getState()
    expect(s.settings).toEqual({ room_visibility: 'private', allow_spectators: 'no' })
    expect(s.view?.settings.room_visibility).toBe('public')
  })

  it('protects only the keys updated during the fetch', () => {
    useRoomStore.setState({ settings: { room_visibility: 'public', allow_spectators: 'no' } })
    const startedAt = useRoomStore.getState().settingsRev
    useRoomStore.getState().updateSetting('allow_spectators', 'yes')

    useRoomStore
      .getState()
      .applyView(viewWith({ room_visibility: 'private', allow_spectators: 'no' }), startedAt)

    expect(useRoomStore.getState().settings).toEqual({
      room_visibility: 'private',
      allow_spectators: 'yes',
    })
  })

  it('lets a fetch started after the update replace the kept value', () => {
    const firstStart = useRoomStore.getState().settingsRev
    useRoomStore.getState().updateSetting('room_visibility', 'private')
    useRoomStore.getState().applyView(viewWith({ room_visibility: 'public' }), firstStart)
    expect(useRoomStore.getState().settings.room_visibility).toBe('private')

    // Re-sync after a reconnect: this fetch started after the update.
    const secondStart = useRoomStore.getState().settingsRev
    useRoomStore.getState().applyView(viewWith({ room_visibility: 'public' }), secondStart)
    expect(useRoomStore.getState().settings.room_visibility).toBe('public')
  })

  it('protects nothing after the room state is reset', () => {
    const startedAt = useRoomStore.getState().settingsRev
    useRoomStore.getState().updateSetting('room_visibility', 'private')
    useRoomStore.getState().leaveRoom()

    useRoomStore.getState().applyView(viewWith({ room_visibility: 'public' }), startedAt)

    expect(useRoomStore.getState().settings).toEqual({ room_visibility: 'public' })
  })
})
