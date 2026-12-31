/**
 * Global UI sounds and their profiles. Unlike game sounds, the player picks
 * these: the `ui_sound_profile` setting chooses one of the maps below, so a
 * profile is the same on every device. Each event keeps its own category,
 * whatever file the profile uses, so its volume channel, the notification
 * sound toggle and do not disturb behave the same in every profile.
 */

import { NotificationType } from '@/lib/api'
import { UiSoundProfile } from '@/lib/preferences'
import { useSettingsStore } from '@/stores/settingsStore'
import type { SfxCategory } from './engine'
import { playCue, type SoundMap } from './soundMap'

export const UI_SOUND_EVENTS = [
  'button',
  'chat_send',
  'chat_receive',
  'dm_send',
  'dm_receive',
  'invite',
  'friend_request',
  'notification',
  'match_found',
  'error',
] as const

export type UiSoundEvent = (typeof UI_SOUND_EVENTS)[number]

/**
 * Category of each UI event: picks the volume channel and gating. The
 * player's own actions and their outcome (sends, errors) stay on the UI
 * channel, outside the notification toggle and do not disturb; alerts from
 * others are notifications.
 */
export const UI_SOUND_CATEGORY: Record<UiSoundEvent, SfxCategory> = {
  button: 'ui',
  chat_send: 'chat',
  chat_receive: 'chat',
  dm_send: 'chat',
  dm_receive: 'notification',
  invite: 'notification',
  friend_request: 'notification',
  notification: 'notification',
  match_found: 'queue',
  error: 'ui',
}

/** The sound of every UI event in each profile. */
export const UI_SOUND_PROFILES: Record<UiSoundProfile, SoundMap<UiSoundEvent>> = {
  // The app's own slots: chat messages chime, the rest keep their slots
  // until their files exist.
  [UiSoundProfile.Classic]: {
    button: 'ui.click',
    chat_send: 'chat.send',
    chat_receive: 'chat.receive',
    dm_send: 'chat.dm_send',
    dm_receive: 'notification.dm',
    invite: 'notification.invite',
    friend_request: 'notification.friend_request',
    notification: 'notification.generic',
    match_found: 'queue.match_found',
    error: 'ui.error',
  },
  // Table sounds from the card, chip and dice sets, so the whole app sounds
  // like the games.
  [UiSoundProfile.Tabletop]: {
    button: 'chip.place',
    chat_send: 'card.play',
    chat_receive: 'card.draw',
    dm_send: 'chip.stack',
    dm_receive: 'chip.handle',
    invite: 'chip.collide',
    friend_request: 'card.deal',
    notification: 'dice.grab',
    match_found: 'card.shuffle',
    error: 'card.discard',
  },
  // Only what needs attention: no button, chat or send sounds.
  [UiSoundProfile.Quiet]: {
    button: null,
    chat_send: null,
    chat_receive: null,
    dm_send: null,
    dm_receive: 'notification.dm',
    invite: 'notification.invite',
    friend_request: 'notification.friend_request',
    notification: 'notification.generic',
    match_found: 'queue.match_found',
    error: 'ui.error',
  },
  [UiSoundProfile.Off]: {
    button: null,
    chat_send: null,
    chat_receive: null,
    dm_send: null,
    dm_receive: null,
    invite: null,
    friend_request: null,
    notification: null,
    match_found: null,
    error: null,
  },
}

/** The profile's map, falling back to classic for an unknown stored value. */
export function uiSoundMap(profile: string | undefined): SoundMap<UiSoundEvent> {
  return UI_SOUND_PROFILES[profile as UiSoundProfile] ?? UI_SOUND_PROFILES[UiSoundProfile.Classic]
}

/**
 * Sounds the `button` event for clicks on app buttons (`.btn`), through one
 * listener on the document. While a game page is open nothing clicks, not
 * even its portaled dialogs: the match has its own game sounds. Returns the
 * cleanup.
 */
export function listenForButtonSounds(doc: Document = document): () => void {
  const onClick = (e: MouseEvent) => {
    const target = e.target instanceof Element ? e.target : null
    const button = target?.closest('button.btn')
    if (!button || (button as HTMLButtonElement).disabled) return
    // Buttons whose action plays its own event (a send) opt out.
    if (button.hasAttribute('data-no-button-sound')) return
    if (doc.querySelector('[data-game-page]')) return
    playUiSound('button')
  }
  doc.addEventListener('click', onClick, true)
  return () => doc.removeEventListener('click', onClick, true)
}

/** Plays a UI event with the player's profile. Silent when it has no sound. */
export function playUiSound(event: UiSoundEvent): void {
  const profile = useSettingsStore.getState().settings.ui_sound_profile
  playCue(uiSoundMap(profile)[event], { category: UI_SOUND_CATEGORY[event] })
}

/**
 * The UI event of a notification pushed by notification-service: invites
 * and friend requests have their own, everything else (achievements,
 * accepted requests, bans) is the generic notification.
 */
export function uiSoundForNotification(type: string | undefined): UiSoundEvent {
  if (type === NotificationType.RoomInvitation) return 'invite'
  if (type === NotificationType.FriendRequest) return 'friend_request'
  return 'notification'
}

/** Errors closer together than this sound once (a burst of failed calls). */
export const ERROR_SOUND_GAP_MS = 1000
let lastErrorSoundAt = Number.NEGATIVE_INFINITY

/**
 * Plays the `error` event for a failed action shown as an error toast, at
 * most once per ERROR_SOUND_GAP_MS.
 */
export function playErrorSound(now: number = Date.now()): void {
  if (now - lastErrorSoundAt < ERROR_SOUND_GAP_MS) return
  lastErrorSoundAt = now
  playUiSound('error')
}
