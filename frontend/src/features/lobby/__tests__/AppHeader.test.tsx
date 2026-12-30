import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useAppStore } from '@/stores/store'
import { ToastProvider } from '@/ui/Toast'
import { AppHeader } from '../components/AppHeader'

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
  useRouterState: () => '/',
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

function renderHeader(onLogout = vi.fn()) {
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
  })

  it('opens the user menu as a floating menu outside the header', async () => {
    const onLogout = vi.fn()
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

  it('toggles the notifications popover from the bell', async () => {
    const { container } = renderHeader()
    const bell = screen.getByTestId('notifications-btn')
    expect(bell).toHaveAttribute('aria-expanded', 'false')
    await userEvent.click(bell)
    const panel = screen.getByTestId('notifications-panel')
    expect(bell).toHaveAttribute('aria-expanded', 'true')
    expect(bell).toHaveAttribute('aria-controls', panel.id)
    expect(container.contains(panel)).toBe(false)
    await userEvent.click(bell)
    expect(screen.queryByTestId('notifications-panel')).toBeNull()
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
})
