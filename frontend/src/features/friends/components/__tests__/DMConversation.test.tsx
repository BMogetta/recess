import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { MouseEvent, ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { blocks } from '@/features/friends/api'
import { useAppStore } from '@/stores/store'
import { Popover } from '@/ui/popover'
import { ToastProvider } from '@/ui/Toast'
import { DMConversation } from '../DMConversation'

vi.mock('@tanstack/react-router', () => ({
  Link: ({
    children,
    to,
    params,
    onClick,
    ...rest
  }: {
    children: ReactNode
    to: string
    params?: { playerId: string }
    onClick?: (e: MouseEvent<HTMLAnchorElement>) => void
  }) => (
    // jsdom cannot navigate; the router would handle the click instead.
    <a
      href={to.replace('$playerId', params?.playerId ?? '')}
      {...rest}
      onClick={e => {
        e.preventDefault()
        onClick?.(e)
      }}
    >
      {children}
    </a>
  ),
}))

vi.mock('@/features/room/api', () => ({
  dm: {
    history: vi.fn().mockResolvedValue([]),
    markRead: vi.fn().mockResolvedValue(undefined),
    send: vi.fn().mockResolvedValue(undefined),
  },
}))

vi.mock('@/features/friends/api', () => ({
  blocks: { block: vi.fn().mockResolvedValue(undefined), unblock: vi.fn() },
}))

async function nextFrame() {
  await act(async () => {
    await new Promise(r => requestAnimationFrame(() => r(null)))
  })
}

// Element the inbox hangs from; removed after each test even when one fails.
let anchor: HTMLButtonElement

function renderConversation(props: { onOpenProfile?: () => void; onPanelClose?: () => void } = {}) {
  anchor = document.createElement('button')
  document.body.appendChild(anchor)
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={client}>
      <ToastProvider>
        <Popover
          open={true}
          onClose={props.onPanelClose ?? vi.fn()}
          anchor={() => anchor}
          aria-labelledby='dm-title'
        >
          <DMConversation
            otherPlayerId='p-ada'
            otherUsername='ada'
            otherAvatar={null}
            titleId='dm-title'
            onBack={vi.fn()}
            onOpenProfile={props.onOpenProfile}
          />
        </Popover>
      </ToastProvider>
    </QueryClientProvider>,
  )
}

describe('DMConversation header', () => {
  afterEach(() => anchor?.remove())

  beforeEach(() => {
    vi.mocked(blocks.block).mockClear()
    useAppStore.setState({
      player: { id: 'p-me', username: 'me', role: 'player', is_bot: false, created_at: '' },
    })
  })

  it('links the avatar and name to the profile', async () => {
    const onOpenProfile = vi.fn()
    renderConversation({ onOpenProfile })
    const link = screen.getByTestId('dm-profile-link')
    expect(link).toHaveAttribute('href', '/profile/p-ada')
    expect(link).toContainElement(screen.getByTestId('avatar-p-ada'))
    expect(screen.getByRole('dialog', { name: 'ada' })).toBeInTheDocument()
    await userEvent.click(link)
    expect(onOpenProfile).toHaveBeenCalledTimes(1)
    fireEvent.click(link, { metaKey: true })
    expect(onOpenProfile).toHaveBeenCalledTimes(1)
  })

  it('has no block button outside the options menu', () => {
    renderConversation()
    expect(screen.queryByTestId('dm-block-btn')).toBeNull()
    expect(screen.queryByRole('button', { name: /block/i })).toBeNull()
  })

  it('blocks only after the menu and the confirmation', async () => {
    renderConversation()
    await userEvent.click(screen.getByRole('button', { name: 'Options for ada' }))
    await nextFrame()
    await userEvent.click(screen.getByRole('menuitem', { name: 'Block' }))
    expect(screen.getByRole('alertdialog', { name: 'Block ada?' })).toBeInTheDocument()
    expect(blocks.block).not.toHaveBeenCalled()
    await userEvent.click(screen.getByTestId('dm-block-dialog-confirm'))
    await waitFor(() => expect(blocks.block).toHaveBeenCalledWith('p-me', 'p-ada'))
    // Once blocked the menu goes away and focus stays in the conversation.
    await waitFor(() =>
      expect(screen.queryByRole('button', { name: 'Options for ada' })).toBeNull(),
    )
    expect(screen.getByTestId('dm-back-btn')).toHaveFocus()
  })

  it('cancels the block with Escape and keeps the conversation open', async () => {
    const onPanelClose = vi.fn()
    renderConversation({ onPanelClose })
    // Let the panel take its initial focus first, or it would steal it back.
    await nextFrame()
    const trigger = screen.getByRole('button', { name: 'Options for ada' })
    act(() => trigger.focus())
    await userEvent.keyboard('{ArrowDown}')
    await nextFrame()
    expect(screen.getByRole('menuitem', { name: 'Block' })).toHaveFocus()
    await userEvent.keyboard('{Enter}')
    expect(screen.getByTestId('dm-block-dialog-cancel')).toHaveFocus()
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(onPanelClose).not.toHaveBeenCalled()
    expect(blocks.block).not.toHaveBeenCalled()
  })
})
