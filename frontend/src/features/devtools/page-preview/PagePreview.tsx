import { useEffect, useState } from 'react'
import { Admin } from '@/features/admin/Admin'
import { Login } from '@/features/auth/Login'
import { DMInboxPanel } from '@/features/friends/components/DMInboxPanel'
import { FriendsPanel } from '@/features/friends/components/FriendsPanel'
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
  PREVIEW_THEMES,
  type PreviewTheme,
  Segmented,
  THEME_LABELS,
  usePreviewTheme,
} from '../games-preview/GamesPreview'
import styles from '../games-preview/GamesPreview.module.css'
import { ME, NOTIFICATIONS, ROOM_ID } from './fixtures'
import { installMockServer } from './mockServer'

export const PREVIEW_PAGES = [
  'lobby',
  'room',
  'profile',
  'friends',
  'dms',
  'notifications',
  'settings',
  'login',
  'admin',
] as const
export type PreviewPage = (typeof PREVIEW_PAGES)[number]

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

export interface PagePreviewSelection {
  page: PreviewPage
  theme: PreviewTheme
}

interface Props extends PagePreviewSelection {
  onChange: (next: Partial<PagePreviewSelection>) => void
}

/**
 * Dev-only preview of the app's pages. A mock backend answers API calls with
 * fixtures and sockets open but stay silent, so the real page components
 * render unchanged without a server.
 */
export function PagePreview({ page, theme, onChange }: Props) {
  usePreviewTheme(theme)
  const [ready, setReady] = useState(false)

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
      <div className={styles.toolbar}>
        <Segmented
          label='Page'
          options={PREVIEW_PAGES}
          value={page}
          getLabel={p => PAGE_LABELS[p]}
          onSelect={p => onChange({ page: p })}
          idPrefix='preview-page'
        />
        <Segmented
          label='Theme'
          options={PREVIEW_THEMES}
          value={theme}
          getLabel={t => THEME_LABELS[t]}
          onSelect={t => onChange({ theme: t })}
          idPrefix='preview-theme'
        />
      </div>
      {ready && <PageBody key={page} page={page} />}
    </div>
  )
}

function noop() {}

function PageBody({ page }: { page: PreviewPage }) {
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
          <NotificationsPanel items={NOTIFICATIONS.items} onClose={noop} />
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
