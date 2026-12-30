import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { AppHeader } from '@/features/lobby/components/AppHeader'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { FriendsEntry as Placement } from '@/lib/preferences'
import { useRoomStore } from '@/stores/roomStore'
import { useSettingsStore } from '@/stores/settingsStore'
import { useAppStore } from '@/stores/store'
import { ToastProvider } from '@/ui/Toast'
import { FriendsLayer } from '../components/FriendsLayer'

vi.mock('@tanstack/react-router', () => ({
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
}))

vi.mock('@/features/notifications/api', () => ({
  notifications: { list: vi.fn().mockResolvedValue({ items: [] }), markRead: vi.fn() },
}))

vi.mock('@/features/room/api', () => ({
  dm: { unreadCount: vi.fn().mockResolvedValue({ count: 0 }) },
}))

vi.mock('@/features/friends/api', () => ({
  friends: {
    list: vi.fn().mockResolvedValue([]),
    pending: vi.fn().mockResolvedValue([
      {
        friend_id: 'p-ana',
        friend_username: 'ana',
        status: 'pending',
        created_at: '2026-01-01T00:00:00Z',
      },
    ]),
  },
  players: { search: vi.fn() },
  presence: { check: vi.fn().mockResolvedValue({}) },
  blocks: { block: vi.fn(), unblock: vi.fn() },
}))

/** The header and the root-level friends layer, as the root layout mounts them. */
function renderShell() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <ToastProvider>
        <AppHeader onLogout={vi.fn()} />
        <FriendsLayer />
      </ToastProvider>
    </QueryClientProvider>,
  )
}

function setPlacement(friends_entry: Placement) {
  act(() => {
    useSettingsStore.setState({
      settings: { ...useSettingsStore.getState().settings, friends_entry },
    })
  })
}

describe('friends entry placement', () => {
  beforeEach(() => {
    useAppStore.setState({
      player: { id: 'p-me', username: 'mogwai', role: 'player', is_bot: false, created_at: '' },
      dmTarget: null,
      friendsOpen: false,
    })
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } })
    useRoomStore.setState({ view: null })
  })

  it('shows only the floating button by default, with the pending count', async () => {
    renderShell()
    const floating = screen.getByTestId('friends-btn')
    expect(screen.queryByTestId('header-friends-btn')).toBeNull()
    expect(await within(floating).findByText('1')).toBeInTheDocument()
    await userEvent.click(floating)
    const panel = screen.getByTestId('friends-panel')
    expect(floating).toHaveAttribute('aria-expanded', 'true')
    expect(floating).toHaveAttribute('aria-controls', panel.id)
  })

  it('shows only the header item when placed in the header, named from its content', async () => {
    setPlacement(Placement.Header)
    renderShell()
    expect(screen.queryByTestId('friends-btn')).toBeNull()
    const item = screen.getByTestId('header-friends-btn')
    await vi.waitFor(() => expect(item).toHaveAccessibleName(/^Friends\s*1$/))
    expect(item).toHaveAttribute('aria-haspopup', 'dialog')
    expect(item).toHaveAttribute('aria-expanded', 'false')

    await userEvent.click(item)
    const panel = screen.getByTestId('friends-panel')
    expect(item).toHaveAttribute('aria-expanded', 'true')
    expect(item).toHaveAttribute('aria-controls', panel.id)
    expect(screen.getByRole('heading', { name: 'Friends' })).toBeInTheDocument()

    await userEvent.click(item)
    expect(screen.queryByTestId('friends-panel')).toBeNull()
  })

  it('returns focus to the header item when the panel closes with Escape', async () => {
    setPlacement(Placement.Header)
    renderShell()
    const item = screen.getByTestId('header-friends-btn')
    await userEvent.click(item)
    expect(screen.getByTestId('friends-panel')).toBeInTheDocument()
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByTestId('friends-panel')).toBeNull()
    expect(item).toHaveFocus()
    expect(useAppStore.getState().friendsOpen).toBe(false)
  })

  it('moves the entry when the setting changes, without remounting the shell', async () => {
    renderShell()
    await userEvent.click(screen.getByTestId('friends-btn'))
    expect(screen.getByTestId('friends-panel')).toBeInTheDocument()

    setPlacement(Placement.Header)
    expect(screen.queryByTestId('friends-btn')).toBeNull()
    expect(screen.getByTestId('header-friends-btn')).toBeInTheDocument()
    // The old anchor is gone, so the open panel closes with it.
    expect(screen.queryByTestId('friends-panel')).toBeNull()

    setPlacement(Placement.Floating)
    expect(screen.getByTestId('friends-btn')).toBeInTheDocument()
    expect(screen.queryByTestId('header-friends-btn')).toBeNull()
  })
})
