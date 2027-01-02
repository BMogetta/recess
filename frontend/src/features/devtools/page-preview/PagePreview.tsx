import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Admin } from '@/features/admin/Admin'
import { Login } from '@/features/auth/Login'
import { DMInboxPanel } from '@/features/friends/components/DMInboxPanel'
import { FriendsPanel } from '@/features/friends/components/FriendsPanel'
import { NOTIFICATIONS_ANCHOR_ID } from '@/features/lobby/components/AppHeader'
import { Lobby } from '@/features/lobby/Lobby'
import { NotificationsPanel } from '@/features/notifications/components/NotificationsPanel'
import { Profile } from '@/features/profile/Profile'
import { Room } from '@/features/room/Room'
import { wsPlayerUrl } from '@/lib/api'
import { queryClient } from '@/lib/queryClient'
import { useSocketStore } from '@/stores/socketStore'
import { useAppStore } from '@/stores/store'
import { SettingsDialog } from '@/ui/Settings'
import { testId } from '@/utils/testId'
import {
  PREVIEW_LANGS,
  PREVIEW_THEMES,
  type PreviewLang,
  Segmented,
  THEME_LABELS,
  usePreviewTheme,
} from '../games-preview/GamesPreview'
import styles from '../games-preview/GamesPreview.module.css'
import { PreviewControlRow, PreviewControls } from '../PreviewControls'
import { ME, NOTIFICATIONS, ROOM_ID, setLobbyScenario, setRoomScenario } from './fixtures'
import { installMockServer } from './mockServer'
import {
  LOBBY_SCENARIOS,
  type LobbyScenario,
  type PagePreviewSelection,
  PREVIEW_PAGES,
  type PreviewPage,
  ROOM_SCENARIOS,
  type RoomScenario,
} from './options'

export { type PagePreviewSelection, PREVIEW_PAGES, type PreviewPage } from './options'

const PAGE_LABELS: Record<PreviewPage, string> = {
  lobby: 'Lobby',
  room: 'Room',
  profile: 'Profile',
  friends: 'Friends',
  dms: 'Messages',
  notifications: 'Notifications',
  settings: 'Settings',
  login: 'Login',
  admin: 'Admin',
}

const ROOM_LABELS: Record<RoomScenario, string> = {
  host: 'Host',
  guest: 'Guest',
  private: 'Private',
  alone: 'Alone',
  full: 'Full 2/2',
  five: '5 seats',
  spectator: 'Spectator',
  solo: 'Solo',
}

const LOBBY_LABELS: Record<LobbyScenario, string> = {
  default: 'Default',
  solo: 'Solo game',
}

/** Switches the UI language for the preview and restores it on unmount. */
function usePreviewLang(lang: PreviewLang | undefined) {
  const { i18n } = useTranslation()
  const initial = useRef(i18n.language)
  useEffect(() => {
    const previous = initial.current
    return () => {
      void i18n.changeLanguage(previous)
    }
  }, [i18n])
  useEffect(() => {
    if (lang) void i18n.changeLanguage(lang)
  }, [lang, i18n])
}

interface Props extends PagePreviewSelection {
  onChange: (next: Partial<PagePreviewSelection>) => void
}

/**
 * Dev-only preview of the app's pages. A mock backend answers API calls with
 * fixtures and sockets open but stay silent, so the real page components
 * render unchanged without a server. The controls float in
 * `PreviewControls`, so the page gets the same space as in the real app.
 */
export function PagePreview({
  page,
  theme,
  room = 'host',
  lobby = 'default',
  lang,
  onChange,
}: Props) {
  usePreviewTheme(theme)
  usePreviewLang(lang)
  const [ready, setReady] = useState(false)
  const [resetKey, setResetKey] = useState(0)

  useEffect(() => {
    const restore = installMockServer()
    const previousPlayer = useAppStore.getState().player
    queryClient.clear()
    // The player gateway carries room events; with the mock socket it opens
    // and stays quiet, so pages read as connected. Connect on the next tick:
    // the root route's own effect, which runs after this one in the same
    // commit, disconnects the gateway while it still sees no player.
    const timer = window.setTimeout(() => {
      useSocketStore.getState().connectGateway(wsPlayerUrl(ME.id))
      setReady(true)
    }, 0)
    return () => {
      window.clearTimeout(timer)
      useSocketStore.getState().disconnectGateway()
      restore()
      queryClient.clear()
      useAppStore.getState().setPlayer(previousPlayer)
    }
  }, [])

  // Signed out only on the login page.
  useEffect(() => {
    useAppStore.getState().setPlayer(page === 'login' ? null : ME)
  }, [page])

  return (
    <div className={styles.root} {...testId('page-preview')}>
      <PreviewControls>
        <PreviewControlRow label='Page'>
          <Segmented
            label='Page'
            options={PREVIEW_PAGES}
            value={page}
            getLabel={p => PAGE_LABELS[p]}
            onSelect={p => onChange({ page: p })}
            idPrefix='preview-page'
          />
        </PreviewControlRow>
        {page === 'lobby' && (
          <PreviewControlRow label='Lobby'>
            <Segmented
              label='Lobby'
              options={LOBBY_SCENARIOS}
              value={lobby}
              getLabel={l => LOBBY_LABELS[l]}
              onSelect={l => onChange({ lobby: l })}
              idPrefix='preview-lobby'
            />
          </PreviewControlRow>
        )}
        {page === 'room' && (
          <PreviewControlRow label='Room'>
            <Segmented
              label='Room'
              options={ROOM_SCENARIOS}
              value={room}
              getLabel={r => ROOM_LABELS[r]}
              onSelect={r => onChange({ room: r })}
              idPrefix='preview-room'
            />
          </PreviewControlRow>
        )}
        <PreviewControlRow label='Theme'>
          <Segmented
            label='Theme'
            options={PREVIEW_THEMES}
            value={theme}
            getLabel={t => THEME_LABELS[t]}
            onSelect={t => onChange({ theme: t })}
            idPrefix='preview-theme'
          />
        </PreviewControlRow>
        <PreviewControlRow label='Language'>
          <Segmented
            label='Language'
            options={PREVIEW_LANGS}
            value={lang ?? 'en'}
            getLabel={l => l.toUpperCase()}
            onSelect={l => onChange({ lang: l })}
            idPrefix='preview-lang'
          />
        </PreviewControlRow>
        <PreviewControlRow label='Tools'>
          <div className={styles.tools}>
            <button
              type='button'
              className='btn btn-ghost btn-sm'
              onClick={() => setResetKey(k => k + 1)}
              {...testId('preview-reset')}
            >
              Reset
            </button>
          </div>
        </PreviewControlRow>
      </PreviewControls>
      {ready && (
        <PageBody
          key={`${page}-${room}-${lobby}-${resetKey}`}
          page={page}
          room={room}
          lobby={lobby}
        />
      )}
    </div>
  )
}

function noop() {}

function PageBody({
  page,
  room,
  lobby,
}: {
  page: PreviewPage
  room: RoomScenario
  lobby: LobbyScenario
}) {
  // Set before the page mounts and fetches, so the first response matches.
  setLobbyScenario(page === 'lobby' ? lobby : 'default')
  setRoomScenario(page === 'room' ? room : 'host')
  // PageBody remounts per page and scenario: drop the previous scenario's
  // cached responses (games, active sessions) once, before the page queries.
  useState(() => queryClient.clear())
  switch (page) {
    case 'lobby':
      return <Lobby />
    case 'room':
      return <Room roomId={ROOM_ID} />
    case 'profile':
      return <Profile playerId={ME.id} />
    case 'friends':
      return (
        <>
          <Lobby />
          <FriendsPanel onClose={noop} onOpenDM={noop} />
        </>
      )
    case 'dms':
      return (
        <>
          <Lobby />
          <DMInboxPanel onClose={noop} initialTarget='p-ada' />
        </>
      )
    case 'notifications':
      return (
        <>
          <Lobby />
          <NotificationsPanel
            items={NOTIFICATIONS.items}
            onClose={noop}
            anchor={() => document.getElementById(NOTIFICATIONS_ANCHOR_ID)}
          />
        </>
      )
    case 'settings':
      return (
        <>
          <Lobby />
          <SettingsDialog onClose={noop} />
        </>
      )
    case 'login':
      return <Login />
    case 'admin':
      return <Admin />
  }
}
