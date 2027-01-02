import { createRootRoute, Outlet } from '@tanstack/react-router'
import { Component, type ReactNode, useEffect, useRef } from 'react'
import { SigningNotices } from '@/features/auth/SigningNotices'
import { ErrorScreen } from '@/features/errors/ErrorScreen'
import { NotFound } from '@/features/errors/NotFound'
import { Splash } from '@/features/errors/Splash'
import { DMInboxPanel } from '@/features/friends/components/DMInboxPanel'
import { FriendsLayer } from '@/features/friends/components/FriendsLayer'
import { AppHeader } from '@/features/lobby/components/AppHeader'
import { useQueueEvents } from '@/features/lobby/hooks/useQueueEvents'
import { useNotificationEvents } from '@/features/notifications/hooks/useNotificationEvents'
import { GlobalHotkeys } from '@/features/shortcuts/GlobalHotkeys'
import { HotkeysRoot } from '@/features/shortcuts/HotkeysRoot'
import { BroadcastBanners } from '@/features/system-status/BroadcastBanners'
import { SystemBanner } from '@/features/system-status/SystemBanner'
import alertsStyles from '@/features/system-status/topAlerts.module.css'
import { auth, DEFAULT_SETTINGS, playerSettings, wsPlayerUrl } from '@/lib/api'
import { getDeviceContextAttrs } from '@/lib/device'
import { i18n } from '@/lib/i18n'
import { loadSessionPlayer } from '@/lib/sessionBoot'
import { clearCachedSettings, loadCachedSettings, saveCachedSettings } from '@/lib/settingsCache'
import {
  cuesOf,
  listenForButtonSounds,
  playUiSound,
  sfx,
  uiSoundForNotification,
  uiSoundMap,
  useBackgroundMusic,
} from '@/lib/sfx'
import { emitErrorLog } from '@/lib/telemetry'
import { useSettingsStore } from '../stores/settingsStore'
import { useSocketStore } from '../stores/socketStore'
import { useAppStore } from '../stores/store'
import { GatewayNotices } from '../ui/GatewayNotices'
import { closeNotepad, NotepadDock } from '../ui/notepad'
import { ToastProvider } from '../ui/Toast'
import { VersionBadge } from '../ui/VersionBadge'

class ErrorBoundary extends Component<{ children: ReactNode }, { error: Error | null }> {
  override state = { error: null }

  static getDerivedStateFromError(error: Error) {
    return { error }
  }

  override componentDidCatch(error: Error, info: React.ErrorInfo) {
    emitErrorLog(error.message, {
      'error.type': 'react.boundary',
      'error.stack': error.stack ?? '',
      'error.component': info.componentStack ?? '',
      ...getDeviceContextAttrs(),
    })
  }

  override render() {
    if (this.state.error) {
      return <ErrorScreen error={this.state.error} onReset={() => this.setState({ error: null })} />
    }
    return this.props.children
  }
}

function RootComponent() {
  const player = useAppStore(s => s.player)
  const setPlayer = useAppStore(s => s.setPlayer)
  const dmTarget = useAppStore(s => s.dmTarget)
  const setDmTarget = useAppStore(s => s.setDmTarget)
  const gateway = useSocketStore(s => s.gateway)
  const disconnectGateway = useSocketStore(s => s.disconnectGateway)
  // The inbox is open while a DM target is set (the header envelope sets
  // '__inbox__', player menus and the friends list set a player id).
  const dmInboxOpen = dmTarget !== null

  // Ranked queue events must be handled on every page, not only the lobby.
  useQueueEvents()
  useNotificationEvents(player?.id)

  // Preload the UI sounds of the player's profile on login.
  const uiSoundProfile = useSettingsStore(s => s.settings.ui_sound_profile)
  useEffect(() => {
    if (player) sfx.preload(...cuesOf(uiSoundMap(uiSoundProfile)))
  }, [player?.id, player, uiSoundProfile])

  // Lobby music outside a game, the game's music on a game page.
  useBackgroundMusic(Boolean(player))

  // App buttons click with the profile's button sound.
  useEffect(() => listenForButtonSounds(), [])

  // Play notification sounds from gateway events: pushed notifications,
  // admin broadcasts and DMs. A DM from the player whose conversation is
  // open already sounds there as a chat message.
  const dmTargetRef = useRef(dmTarget)
  dmTargetRef.current = dmTarget
  useEffect(() => {
    if (!gateway) return
    const off = gateway.on(event => {
      if (event.type === 'notification_received') {
        playUiSound(uiSoundForNotification(event.payload.type))
      }
      if (event.type === 'broadcast') playUiSound('notification')
      if (event.type === 'dm_received' && event.payload.from !== dmTargetRef.current) {
        playUiSound('dm_receive')
      }
    })
    return () => off()
  }, [gateway])

  useEffect(() => {
    if (!player) {
      disconnectGateway()
      // No navbar toggle without a player: the note stays, the panel closes.
      closeNotepad()
    }
  }, [player, disconnectGateway])

  // Leaves the app only once auth-service ended the session: otherwise the
  // next load would refresh straight back in. AppHeader says it failed.
  async function handleLogout(): Promise<boolean> {
    if (!(await auth.logout())) return false
    clearCachedSettings()
    setPlayer(null)
    window.location.href = '/login'
    return true
  }

  return (
    <ToastProvider>
      <HotkeysRoot>
        <GatewayNotices />
        <SigningNotices />
        <ErrorBoundary>
          <div className='app-shell'>
            <div className={alertsStyles.topAlerts}>
              <SystemBanner />
              <BroadcastBanners />
            </div>
            {player && <AppHeader onLogout={handleLogout} />}
            {/* The private notepad docks beside every page (or floats over it). */}
            <NotepadDock>
              <div className='app-main' data-friends-clear={player ? '' : undefined}>
                <Outlet />
              </div>
            </NotepadDock>
          </div>

          {player && (
            <>
              <FriendsLayer />

              {dmInboxOpen && (
                <DMInboxPanel
                  key={dmTarget}
                  onClose={() => setDmTarget(null)}
                  initialTarget={dmTarget === '__inbox__' ? null : dmTarget}
                />
              )}
            </>
          )}

          <GlobalHotkeys />
          <VersionBadge />
        </ErrorBoundary>
      </HotkeysRoot>
    </ToastProvider>
  )
}

export const Route = createRootRoute({
  // Runs before any child route's beforeLoad, so requireAuth guards always
  // read an already-resolved player from the store instead of null.
  beforeLoad: async () => {
    const { setPlayer } = useAppStore.getState()
    const { connectGateway } = useSocketStore.getState()
    const { hydrateSettings, setSettings } = useSettingsStore.getState()

    const boot = await loadSessionPlayer()
    if (boot.status === 'signed_out') {
      setPlayer(null)
      return
    }
    if (boot.status === 'unavailable') {
      // auth-service could not answer: a player already signed in stays
      // signed in. On a first load there is nobody yet, so child routes with
      // requireAuth redirect to /login, which explains the outage and returns
      // to the app once the background refresh works.
      return
    }
    const p = boot.player

    // Until this player's server settings arrive, show the ones cached for
    // this player on this device, or the defaults: never another player's.
    // Runs before the first render (the splash covers the wait), so there
    // is no flash of default values.
    if (useSettingsStore.getState().hydratedFor !== p.id) {
      setSettings(loadCachedSettings(p.id) ?? DEFAULT_SETTINGS)
      // Locales other than English load on demand: wait for the cached
      // one here too, so the first render is already in that language.
      const language = useSettingsStore.getState().settings.language
      if (language) await i18n.loadLanguages(language).catch(() => {})
    }
    setPlayer(p)
    connectGateway(wsPlayerUrl(p.id))

    // Fetch fresh settings from the backend in the background.
    // Non-fatal: cached or default values remain on failure, and changes
    // stay local until a later load succeeds.
    playerSettings
      .get(p.id)
      .then(raw => {
        // Dropped when another player signed in while it was in flight.
        if (useAppStore.getState().player?.id !== p.id) return
        hydrateSettings(raw)
        saveCachedSettings(p.id, useSettingsStore.getState().settings)
      })
      .catch(() => {})
  },

  // Shown while beforeLoad is awaiting auth.me().
  pendingComponent: Splash,
  pendingMs: 0,

  component: RootComponent,
  notFoundComponent: NotFound,
})
