import { useEffect } from 'react'
import { create } from 'zustand'
import { useSettingsStore } from '@/stores/settingsStore'
import { currentMusicPlace } from './places'
import { musicPlayer, musicVolume } from './player'

/**
 * How long a game page's music outlives the page when the player moves on to
 * another game page. A rematch remounts the game route and loads the new
 * session before it knows the game again; the grace keeps the game's music
 * playing through that instead of a detour to the lobby music; the rematch
 * fallback goes through the room page first, so that counts too. Leaving for
 * any other page (the lobby after a forfeit) releases the game music at once.
 */
export const GAME_MUSIC_GRACE_MS = 2000

interface MusicGameState {
  /** The game whose page is open, if any. */
  gameId: string | null
  /** Bumped by every claim, so a stale release does not clear a newer one. */
  claim: number
}

/** Exported for tests. */
export const useMusicGameStore = create<MusicGameState>(() => ({ gameId: null, claim: 0 }))

/** Whether the browser is on a page a rematch passes through: a game or a room. */
function onRematchPage(): boolean {
  if (typeof window === 'undefined') return false
  const path = window.location.pathname
  return path.startsWith('/game/') || path.startsWith('/rooms/')
}

/**
 * Marks a game page as open while the calling component is mounted, so that
 * game's music plays instead of the lobby music. `undefined` (the session is
 * still loading) claims nothing and keeps what plays.
 */
export function useGameMusic(gameId: string | undefined): void {
  useEffect(() => {
    if (!gameId) return
    const claim = useMusicGameStore.getState().claim + 1
    useMusicGameStore.setState({ gameId, claim })
    return () => {
      const release = () => {
        if (useMusicGameStore.getState().claim === claim) {
          useMusicGameStore.setState({ gameId: null })
        }
      }
      // The router has already moved to the new location when the old page
      // unmounts: only a rematch (another game page or the room) needs the grace.
      if (onRematchPage()) setTimeout(release, GAME_MUSIC_GRACE_MS)
      else release()
    }
  }, [gameId])
}

/**
 * Drives the music player from the app shell: the current place (a game page
 * or the lobby profile of the `lobby_music` setting) and the music volume.
 * Nothing plays until the player is signed in.
 */
export function useBackgroundMusic(signedIn: boolean): void {
  const gameId = useMusicGameStore(s => s.gameId)
  const lobbyMusic = useSettingsStore(s => s.settings.lobby_music)
  const volume = useSettingsStore(s => musicVolume(s.settings))

  useEffect(() => {
    musicPlayer.update(currentMusicPlace({ signedIn, gameId, lobbyMusic }), volume)
  }, [signedIn, gameId, lobbyMusic, volume])

  useEffect(() => () => musicPlayer.update(null, 0), [])
}
