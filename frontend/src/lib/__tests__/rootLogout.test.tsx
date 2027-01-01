import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ComponentType, ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from 'vitest'
import { auth, DEFAULT_SETTINGS } from '@/lib/api'
import { loadCachedSettings, saveCachedSettings } from '@/lib/settingsCache'
import { Route } from '@/routes/__root'
import { useSocketStore } from '@/stores/socketStore'
import { useAppStore } from '@/stores/store'

vi.mock('@tanstack/react-router', async importOriginal => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    Outlet: () => null,
    Link: ({
      children,
      to: _to,
      params: _params,
      ...rest
    }: {
      children: ReactNode
      to: string
      params?: unknown
    }) => (
      <a href='/x' {...rest}>
        {children}
      </a>
    ),
    useRouterState: ({ select }: { select: (s: { location: { pathname: string } }) => unknown }) =>
      select({ location: { pathname: '/' } }),
    useNavigate: () => vi.fn(),
  }
})

vi.mock('@/lib/api', async importOriginal => {
  const actual = await importOriginal<typeof import('@/lib/api')>()
  return { ...actual, auth: { ...actual.auth, logout: vi.fn() } }
})

vi.mock('@/features/notifications/api', () => ({
  notifications: {
    list: vi.fn().mockResolvedValue({ items: [] }),
    markRead: vi.fn().mockResolvedValue(undefined),
  },
}))
vi.mock('@/features/room/api', () => ({
  dm: { unreadCount: vi.fn().mockResolvedValue({ count: 0 }) },
}))
vi.mock('@/features/friends/components/FriendsLayer', () => ({ FriendsLayer: () => null }))
vi.mock('@/features/lobby/hooks/useQueueEvents', () => ({ useQueueEvents: () => {} }))
vi.mock('@/features/notifications/hooks/useNotificationEvents', () => ({
  useNotificationEvents: () => {},
}))

const ana = { id: 'p-ana', username: 'ana', role: 'player' as const, is_bot: false, created_at: '' }

function renderRoot() {
  const Root = Route.options.component as ComponentType
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <Root />
    </QueryClientProvider>,
  )
}

async function logOut() {
  await userEvent.click(screen.getByTestId('user-menu-trigger'))
  await userEvent.click(screen.getByRole('menuitem', { name: /log out/i }))
}

describe('root logout', () => {
  let disconnectGateway: Mock<() => void>
  const location = window.location

  beforeEach(() => {
    localStorage.clear()
    disconnectGateway = vi.fn<() => void>()
    useSocketStore.setState({ gateway: null, disconnectGateway })
    useAppStore.setState({ player: ana, dmTarget: null })
    saveCachedSettings(ana.id, { ...DEFAULT_SETTINGS, show_move_hints: false })
    // jsdom cannot navigate: record where the handler sends the player.
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { ...location, pathname: '/', href: 'http://localhost/' },
    })
  })

  afterEach(() => {
    Object.defineProperty(window, 'location', { configurable: true, value: location })
  })

  it('keeps the player signed in and says so when auth-service did not end the session', async () => {
    vi.mocked(auth.logout).mockResolvedValue(false)
    renderRoot()
    await logOut()

    expect(await screen.findByText(/could not log out/i)).toBeInTheDocument()
    expect(useAppStore.getState().player).toEqual(ana)
    expect(loadCachedSettings(ana.id)).not.toBeNull()
    expect(disconnectGateway).not.toHaveBeenCalled()
    expect(window.location.href).toBe('http://localhost/')
  })

  it('clears the player, the cached settings and the gateway once the session ended', async () => {
    vi.mocked(auth.logout).mockResolvedValue(true)
    renderRoot()
    await logOut()

    await waitFor(() => expect(useAppStore.getState().player).toBeNull())
    expect(loadCachedSettings(ana.id)).toBeNull()
    expect(disconnectGateway).toHaveBeenCalled()
    expect(window.location.href).toBe('/login')
    expect(screen.queryByText(/could not log out/i)).toBeNull()
  })
})
