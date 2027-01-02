import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { notifications } from '@/features/notifications/api'
import { useRoomStore } from '@/stores/roomStore'
import { useSettingsStore } from '@/stores/settingsStore'
import { useAppStore } from '@/stores/store'
import { useNotepad } from '@/ui/notepad'
import { ToastProvider } from '@/ui/Toast'
import { AppHeader } from '../components/AppHeader'

const mockPath = vi.hoisted(() => ({ current: '/' }))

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
    select({ location: { pathname: mockPath.current } }),
}))

vi.mock('@/features/notifications/api', () => ({
  notifications: {
    list: vi.fn().mockResolvedValue({ items: [] }),
    markRead: vi.fn().mockResolvedValue(undefined),
  },
}))

vi.mock('@/features/room/api', () => ({
  dm: { unreadCount: vi.fn().mockResolvedValue({ count: 0 }) },
}))

function renderHeader(onLogout = vi.fn().mockResolvedValue(true)) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <ToastProvider>
        <AppHeader onLogout={onLogout} />
        <main>Page content</main>
      </ToastProvider>
    </QueryClientProvider>,
  )
}

async function nextFrame() {
  await act(async () => {
    await new Promise(r => requestAnimationFrame(() => r(null)))
  })
}

describe('AppHeader overlays', () => {
  beforeEach(() => {
    useAppStore.setState({
      player: { id: 'p-me', username: 'mogwai', role: 'owner', is_bot: false, created_at: '' },
      dmTarget: null,
    })
    useSettingsStore.setState({
      settings: { ...useSettingsStore.getState().settings, show_move_hints: true },
    })
    useRoomStore.setState({ view: null })
    window.sessionStorage.clear()
    mockPath.current = '/'
  })

  it('opens the user menu as a floating menu outside the header', async () => {
    const onLogout = vi.fn().mockResolvedValue(true)
    const { container } = renderHeader(onLogout)
    const trigger = screen.getByTestId('user-menu-trigger')
    expect(trigger).toHaveAttribute('aria-haspopup', 'menu')
    await userEvent.click(trigger)
    const menu = screen.getByRole('menu', { name: 'mogwai' })
    expect(container.contains(menu)).toBe(false)
    expect(within(menu).getByRole('menuitem', { name: 'Admin' })).toBeInTheDocument()
    await nextFrame()
    expect(within(menu).getAllByRole('menuitem')[0]).toHaveFocus()
    await userEvent.click(within(menu).getByRole('menuitem', { name: /log out/i }))
    expect(onLogout).toHaveBeenCalledTimes(1)
    expect(screen.queryByRole('menu')).toBeNull()
  })

  it('carries the notepad toggle and publishes its height for what sticks below it', async () => {
    useNotepad.setState({ open: false, text: '' })
    const { unmount } = renderHeader()
    const header = screen.getByRole('banner')
    const toggle = within(header).getByRole('button', { name: 'Notes' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    await userEvent.click(toggle)
    expect(useNotepad.getState().open).toBe(true)
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    act(() => useNotepad.setState({ open: false, text: 'a note' }))
    expect(within(header).getByRole('button', { name: 'Notes (has text)' })).toBeInTheDocument()
    expect(document.documentElement.style.getPropertyValue('--app-header-h')).toMatch(/px$/)
    unmount()
    expect(document.documentElement.style.getPropertyValue('--app-header-h')).toBe('')
    useNotepad.setState({ open: false, text: '' })
  })

  it('says so when logout fails', async () => {
    renderHeader(vi.fn().mockResolvedValue(false))
    await userEvent.click(screen.getByTestId('user-menu-trigger'))
    await userEvent.click(screen.getByRole('menuitem', { name: /log out/i }))
    expect(
      await screen.findByText('Could not log out. Check your connection and try again.'),
    ).toBeInTheDocument()
  })

  it('opens the feedback form from the user menu', async () => {
    renderHeader()
    await userEvent.click(screen.getByTestId('user-menu-trigger'))
    const menu = screen.getByRole('menu', { name: 'mogwai' })
    await userEvent.click(within(menu).getByRole('menuitem', { name: 'Send feedback' }))
    const dialog = screen.getByRole('dialog', { name: 'Send feedback' })
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('toggles the notifications popover from the bell', async () => {
    const { container } = renderHeader()
    const bell = screen.getByTestId('notifications-btn')
    expect(bell).toHaveAttribute('aria-expanded', 'false')
    await userEvent.click(bell)
    const panel = screen.getByTestId('notifications-panel')
    expect(bell).toHaveAttribute('aria-expanded', 'true')
    expect(bell).toHaveAttribute('aria-controls', panel.id)
    expect(container.contains(panel)).toBe(false)
    const callsBeforeClose = vi.mocked(notifications.list).mock.calls.length
    await userEvent.click(bell)
    expect(screen.queryByTestId('notifications-panel')).toBeNull()
    // Closing from the bell still refreshes the list and its unread badge.
    await vi.waitFor(() =>
      expect(vi.mocked(notifications.list).mock.calls.length).toBeGreaterThan(callsBeforeClose),
    )
  })

  it('reflects the DM inbox state on the envelope and toggles it', async () => {
    renderHeader()
    const envelope = screen.getByTestId('dm-envelope-btn')
    expect(envelope).toHaveAttribute('aria-expanded', 'false')
    await userEvent.click(envelope)
    expect(useAppStore.getState().dmTarget).toBe('__inbox__')
    expect(envelope).toHaveAttribute('aria-expanded', 'true')
    await userEvent.click(envelope)
    expect(useAppStore.getState().dmTarget).toBeNull()
  })

  it('opens the rulebook on the game of the room being viewed', async () => {
    mockPath.current = '/rooms/r-1'
    useRoomStore.setState({
      view: {
        room: { id: 'r-1', game_id: 'borderwatch' },
        players: [],
        settings: {},
      } as unknown as ReturnType<typeof useRoomStore.getState>['view'],
    })
    renderHeader()
    await userEvent.click(screen.getByTestId('rules-btn'))
    expect(screen.getByRole('tab', { name: /Borderwatch/ })).toHaveAttribute(
      'aria-selected',
      'true',
    )
  })

  it('opens the rulebook on the last viewed game outside a game or room', async () => {
    window.sessionStorage.setItem('recess.rules.lastGame', 'centralyard')
    renderHeader()
    await userEvent.click(screen.getByTestId('rules-btn'))
    expect(screen.getByRole('tab', { name: 'Central Yard' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
  })
})
