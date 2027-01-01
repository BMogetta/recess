import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { MouseEvent, ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { blocks } from '@/features/friends/api'
import { dm } from '@/features/room/api'
import { keys } from '@/lib/queryClient'
import type { DirectMessage } from '@/lib/schema-generated.zod'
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
    markConversationRead: vi.fn().mockResolvedValue(undefined),
    send: vi.fn().mockResolvedValue(undefined),
  },
}))

const playUiSound = vi.hoisted(() => vi.fn())
vi.mock('@/lib/sfx', async importOriginal => ({
  ...(await importOriginal<typeof import('@/lib/sfx')>()),
  playUiSound,
}))

vi.mock('@/features/friends/api', () => ({
  blocks: { block: vi.fn().mockResolvedValue(undefined), unblock: vi.fn() },
}))

const chat = vi.hoisted(() => ({ enabled: true }))
vi.mock('@/hooks/useChatEnabled', () => ({ useChatEnabled: () => chat.enabled }))

async function nextFrame() {
  await act(async () => {
    await new Promise(r => requestAnimationFrame(() => r(null)))
  })
}

// Element the inbox hangs from; removed after each test even when one fails.
let anchor: HTMLButtonElement
let client: QueryClient

function renderConversation(props: { onOpenProfile?: () => void; onPanelClose?: () => void } = {}) {
  anchor = document.createElement('button')
  document.body.appendChild(anchor)
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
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

  it('plays dm_send once a DM is sent, with no click sound on the send button', async () => {
    playUiSound.mockClear()
    renderConversation()
    // The panel moves focus to its first control a frame after opening; typing
    // before that would lose keystrokes to the focus move.
    await waitFor(() => expect(screen.getByTestId('dm-back-btn')).toHaveFocus())
    await userEvent.type(screen.getByTestId('dm-input'), 'hi')
    expect(screen.getByTestId('dm-input')).toHaveValue('hi')
    expect(screen.getByTestId('dm-send-btn')).toHaveAttribute('data-no-button-sound')
    await userEvent.click(screen.getByTestId('dm-send-btn'))
    await waitFor(() => expect(playUiSound).toHaveBeenCalledWith('dm_send'))
    expect(playUiSound).toHaveBeenCalledTimes(1)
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

function dmMessage(id: string, second: number, overrides?: Partial<DirectMessage>): DirectMessage {
  return {
    message_id: id,
    sender_id: 'p-ada',
    receiver_id: 'p-me',
    content: `message ${id}`,
    reported: false,
    hidden: false,
    read_at: '2026-01-01T01:00:00Z',
    timestamp: new Date(Date.UTC(2026, 0, 1, 0, 0, second)).toISOString(),
    ...overrides,
  }
}

/** A full page of 50 messages, ids `${prefix}0` to `${prefix}49`. */
function fullPage(prefix: string, startSecond: number): DirectMessage[] {
  return Array.from({ length: 50 }, (_, i) => dmMessage(`${prefix}${i}`, startSecond + i))
}

describe('DMConversation history', () => {
  afterEach(() => anchor?.remove())

  beforeEach(() => {
    vi.mocked(dm.history).mockReset()
    vi.mocked(dm.markConversationRead).mockReset().mockResolvedValue(undefined)
    useAppStore.setState({
      player: { id: 'p-me', username: 'me', role: 'player', is_bot: false, created_at: '' },
    })
  })

  it('loads earlier messages from the oldest one held', async () => {
    vi.mocked(dm.history)
      .mockResolvedValueOnce(fullPage('n', 100))
      .mockResolvedValueOnce([dmMessage('o1', 1), dmMessage('o2', 2)])
    renderConversation()

    await userEvent.click(await screen.findByRole('button', { name: 'Load earlier messages' }))

    expect(await screen.findByText('message o1')).toBeInTheDocument()
    expect(dm.history).toHaveBeenLastCalledWith('p-me', 'p-ada', { before: 'n0' })
    expect(screen.getByText('message n49')).toBeInTheDocument()
    // The older page was short, so it was the oldest one.
    expect(screen.queryByRole('button', { name: 'Load earlier messages' })).toBeNull()
  })

  it('offers no earlier messages when the newest page is the whole history', async () => {
    vi.mocked(dm.history).mockResolvedValue([dmMessage('a', 1)])
    renderConversation()
    expect(await screen.findByText('message a')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Load earlier messages' })).toBeNull()
  })

  it('marks the whole conversation read on open, not message by message', async () => {
    vi.mocked(dm.history).mockResolvedValue([
      dmMessage('u1', 1, { read_at: undefined }),
      dmMessage('u2', 2, { read_at: undefined }),
    ])
    renderConversation()
    expect(await screen.findByText('message u2')).toBeInTheDocument()
    await waitFor(() => expect(dm.markConversationRead).toHaveBeenCalledWith('p-me', 'p-ada'))
    // One request covers the open and the unread page it loaded.
    await new Promise(r => setTimeout(r, 0))
    expect(dm.markConversationRead).toHaveBeenCalledTimes(1)
  })

  it('keeps older pages when the newest page is refetched', async () => {
    const newest = fullPage('n', 100)
    vi.mocked(dm.history)
      .mockResolvedValueOnce(newest)
      .mockResolvedValueOnce([dmMessage('o1', 1)])
      // The poll: the same newest page moved on by one new message.
      .mockResolvedValueOnce([...newest.slice(1), dmMessage('new', 200)])
    renderConversation()

    await userEvent.click(await screen.findByRole('button', { name: 'Load earlier messages' }))
    expect(await screen.findByText('message o1')).toBeInTheDocument()

    await act(() => client.refetchQueries({ queryKey: keys.dmHistory('p-me', 'p-ada') }))

    expect(await screen.findByText('message new')).toBeInTheDocument()
    expect(screen.getByText('message o1')).toBeInTheDocument()
    expect(screen.getByText('message n0')).toBeInTheDocument()
  })

  it('marks it read on open even with nothing unread in the loaded page', async () => {
    vi.mocked(dm.history).mockResolvedValue([dmMessage('a', 1)])
    renderConversation()
    expect(await screen.findByText('message a')).toBeInTheDocument()
    expect(dm.markConversationRead).toHaveBeenCalledTimes(1)
  })
})

describe('DMConversation while chat is paused', () => {
  afterEach(() => {
    anchor?.remove()
    chat.enabled = true
  })

  beforeEach(() => {
    useAppStore.setState({
      player: { id: 'p-me', username: 'me', role: 'player', is_bot: false, created_at: '' },
    })
  })

  it('replaces the input with the paused notice', () => {
    chat.enabled = false
    renderConversation()
    expect(screen.getByTestId('dm-paused')).toHaveTextContent(
      'Direct messages are temporarily disabled.',
    )
    expect(screen.getByRole('status')).toBe(screen.getByTestId('dm-paused'))
    expect(screen.queryByTestId('dm-input')).toBeNull()
    expect(screen.queryByTestId('dm-emoji-btn')).toBeNull()
    expect(screen.queryByTestId('dm-send-btn')).toBeNull()
  })

  it('shows the input and no notice while chat is on', () => {
    renderConversation()
    expect(screen.getByTestId('dm-input')).toBeInTheDocument()
    expect(screen.getByTestId('dm-emoji-btn')).toBeInTheDocument()
    expect(screen.getByTestId('dm-send-btn')).toBeInTheDocument()
    expect(screen.queryByTestId('dm-paused')).toBeNull()
  })
})

describe('DMConversation input', () => {
  afterEach(() => anchor?.remove())

  beforeEach(() => {
    vi.mocked(dm.send).mockClear()
    useAppStore.setState({
      player: { id: 'p-me', username: 'me', role: 'player', is_bot: false, created_at: '' },
    })
  })

  it('caps the input at the room chat limit', () => {
    renderConversation()
    expect(screen.getByTestId('dm-input')).toHaveAttribute('maxLength', '500')
  })

  it('does not send a message that shows nothing', async () => {
    renderConversation()
    const input = screen.getByTestId('dm-input')
    fireEvent.change(input, { target: { value: '   \u200B  ' } })
    expect(screen.getByTestId('dm-send-btn')).toBeDisabled()
    fireEvent.submit(input.closest('form') as HTMLFormElement)
    expect(dm.send).not.toHaveBeenCalled()
    expect(input).toHaveValue('   \u200B  ')
  })

  it('sends the trimmed text', async () => {
    renderConversation()
    const input = screen.getByTestId('dm-input')
    fireEvent.change(input, { target: { value: '  see you  ' } })
    fireEvent.submit(input.closest('form') as HTMLFormElement)
    await waitFor(() => expect(dm.send).toHaveBeenCalledWith('p-me', 'p-ada', 'see you'))
  })
})
