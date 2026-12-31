/**
 * Global UI sounds and their profiles. Unlike game sounds, the player picks
 * these: the `ui_sound_profile` setting chooses one of the maps below, so a
 * profile is the same on every device. Each event keeps its own category,
 * whatever file the profile uses, so its volume channel, the notification
 * sound toggle and do not disturb behave the same in every profile.
 */

import { UiSoundProfile } from '@/lib/preferences'
import { useSettingsStore } from '@/stores/settingsStore'
import type { SfxCategory } from './engine'
import { playCue, type SoundMap } from './soundMap'

export const UI_SOUND_EVENTS = [
  'button',
  'chat_receive',
  'dm_receive',
  'invite',
  'match_found',
] as const

export type UiSoundEvent = (typeof UI_SOUND_EVENTS)[number]

/** Category of each UI event: picks the volume channel and gating. */
export const UI_SOUND_CATEGORY: Record<UiSoundEvent, SfxCategory> = {
  button: 'ui',
  chat_receive: 'chat',
  dm_receive: 'notification',
  invite: 'notification',
  match_found: 'queue',
}

/** The sound of every UI event in each profile. */
export const UI_SOUND_PROFILES: Record<UiSoundProfile, SoundMap<UiSoundEvent>> = {
  // The sounds the app always had: chat messages chime, button clicks and
  // the alerts keep their own slots until their files exist.
  [UiSoundProfile.Classic]: {
    button: 'ui.click',
    chat_receive: 'chat.receive',
    dm_receive: 'notification.dm',
    invite: 'notification.invite',
    match_found: 'queue.match_found',
  },
  // Table sounds from the card and chip sets, so the whole app sounds like
  // the games.
  [UiSoundProfile.Tabletop]: {
    button: 'chip.place',
    chat_receive: 'card.draw',
    dm_receive: 'chip.handle',
    invite: 'chip.collide',
    match_found: 'card.shuffle',
  },
  // Only what needs attention: no button or chat sounds.
  [UiSoundProfile.Quiet]: {
    button: null,
    chat_receive: null,
    dm_receive: 'notification.dm',
    invite: 'notification.invite',
    match_found: 'queue.match_found',
  },
  [UiSoundProfile.Off]: {
    button: null,
    chat_receive: null,
    dm_receive: null,
    invite: null,
    match_found: null,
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
