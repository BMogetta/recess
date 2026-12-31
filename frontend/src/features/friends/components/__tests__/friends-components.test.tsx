import { act, fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { MouseEvent, ReactNode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/lib/i18n'
import { defaultAvatarSpec } from '@/ui/avatar'
import { avatarDataUri } from '@/ui/avatar/renderAvatar'
import { Popover } from '@/ui/popover'
import { FriendItem } from '../FriendItem'
import { PendingRequestItem } from '../PendingRequestItem'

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
    params?: Record<string, string>
    onClick?: (e: MouseEvent<HTMLAnchorElement>) => void
  }) => (
    // jsdom cannot navigate; the router would handle the click instead.
    <a
      href={to.replace(/\$(\w+)/g, (_, k: string) => params?.[k] ?? '')}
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

async function nextFrame() {
  await act(async () => {
    await new Promise(r => requestAnimationFrame(() => r(null)))
  })
}

// ---------------------------------------------------------------------------
// FriendItem
// ---------------------------------------------------------------------------

describe('FriendItem', () => {
  const defaults = {
    friendId: 'f1',
    username: 'alice',
    avatar: defaultAvatarSpec('custom-face'),
    online: true,
    onDM: vi.fn(),
    onRemove: vi.fn(),
    onBlock: vi.fn(),
    removePending: false,
    blockPending: false,
  }

  async function openMenu() {
    await userEvent.click(screen.getByRole('button', { name: 'Options for alice' }))
    await nextFrame()
  }

  it('renders username and presence', () => {
    render(<FriendItem {...defaults} />)
    expect(screen.getByTestId('friend-f1')).toBeInTheDocument()
    expect(screen.getByText('alice')).toBeInTheDocument()
    expect(screen.getByRole('img', { name: 'Online' })).toBeInTheDocument()
  })

  it('messages the friend from the chat icon button', async () => {
    const onDM = vi.fn()
    render(<FriendItem {...defaults} onDM={onDM} />)
    await userEvent.click(screen.getByRole('button', { name: 'Message alice' }))
    expect(onDM).toHaveBeenCalledWith('f1')
  })

  it('links the avatar and name to the profile', async () => {
    const onOpenProfile = vi.fn()
    render(<FriendItem {...defaults} onOpenProfile={onOpenProfile} />)
    const link = screen.getByTestId('friend-profile-link')
    expect(link).toHaveAttribute('href', '/profile/f1')
    expect(link).toContainElement(screen.getByTestId('avatar-f1'))
    expect(link).toHaveTextContent('alice')
    await userEvent.click(link)
    expect(onOpenProfile).toHaveBeenCalledTimes(1)
  })

  it('keeps remove and block out of the row until the menu opens', async () => {
    render(<FriendItem {...defaults} />)
    expect(screen.queryByTestId('remove-btn')).toBeNull()
    expect(screen.queryByTestId('block-btn')).toBeNull()
    await openMenu()
    expect(screen.getByRole('menuitem', { name: 'Remove friend' })).toBeInTheDocument()
    expect(screen.getByRole('menuitem', { name: 'Block' })).toBeInTheDocument()
  })

  it('removes only after the confirmation', async () => {
    const onRemove = vi.fn()
    render(<FriendItem {...defaults} onRemove={onRemove} />)
    await openMenu()
    await userEvent.click(screen.getByTestId('remove-btn'))
    expect(screen.getByRole('alertdialog', { name: 'Remove alice?' })).toBeInTheDocument()
    expect(onRemove).not.toHaveBeenCalled()
    await userEvent.click(screen.getByTestId('remove-friend-dialog-confirm'))
    expect(onRemove).toHaveBeenCalledWith('f1')
    expect(screen.queryByRole('alertdialog')).toBeNull()
  })

  it('does not remove when the confirmation is cancelled', async () => {
    const onRemove = vi.fn()
    render(<FriendItem {...defaults} onRemove={onRemove} />)
    await openMenu()
    await userEvent.click(screen.getByTestId('remove-btn'))
    await userEvent.click(screen.getByTestId('remove-friend-dialog-cancel'))
    expect(onRemove).not.toHaveBeenCalled()
    expect(screen.queryByRole('alertdialog')).toBeNull()
  })

  it('blocks with username and avatar after the confirmation', async () => {
    const onBlock = vi.fn()
    render(<FriendItem {...defaults} onBlock={onBlock} />)
    await openMenu()
    await userEvent.click(screen.getByTestId('block-btn'))
    expect(screen.getByRole('alertdialog', { name: 'Block alice?' })).toBeInTheDocument()
    expect(onBlock).not.toHaveBeenCalled()
    await userEvent.click(screen.getByTestId('block-friend-dialog-confirm'))
    expect(onBlock).toHaveBeenCalledWith('f1', 'alice', defaults.avatar)
  })

  it('reaches block and its confirmation with the keyboard only', async () => {
    const onBlock = vi.fn()
    render(<FriendItem {...defaults} onBlock={onBlock} />)
    const trigger = screen.getByRole('button', { name: 'Options for alice' })
    act(() => trigger.focus())
    await userEvent.keyboard('{ArrowUp}')
    await nextFrame()
    expect(screen.getByRole('menuitem', { name: 'Block' })).toHaveFocus()
    await userEvent.keyboard('{Enter}')
    const dialog = screen.getByRole('alertdialog', { name: 'Block alice?' })
    // Cancel takes the initial focus, so Enter right away is harmless.
    expect(screen.getByTestId('block-friend-dialog-cancel')).toHaveFocus()
    await userEvent.keyboard('{Escape}')
    expect(dialog).not.toBeInTheDocument()
    expect(onBlock).not.toHaveBeenCalled()
  })

  it('keeps the surrounding panel open while the confirmation is shown and cancelled', async () => {
    const anchor = document.createElement('button')
    document.body.appendChild(anchor)
    const onClose = vi.fn()
    render(
      <Popover open={true} onClose={onClose} anchor={() => anchor} aria-label='Friends'>
        <FriendItem {...defaults} />
      </Popover>,
    )
    await nextFrame()
    await openMenu()
    await userEvent.click(screen.getByTestId('block-btn'))
    expect(screen.getByRole('alertdialog')).toBeInTheDocument()
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(screen.getByRole('dialog', { name: 'Friends' })).toBeInTheDocument()
    expect(onClose).not.toHaveBeenCalled()
    anchor.remove()
  })

  it('does not close the panel on a modified click of the profile link', () => {
    const onOpenProfile = vi.fn()
    render(<FriendItem {...defaults} onOpenProfile={onOpenProfile} />)
    fireEvent.click(screen.getByTestId('friend-profile-link'), { ctrlKey: true })
    expect(onOpenProfile).not.toHaveBeenCalled()
  })

  it('disables the remove item while the removal runs', async () => {
    render(<FriendItem {...defaults} removePending={true} />)
    expect(screen.getByTestId('friend-f1')).toHaveAttribute('aria-busy', 'true')
    await openMenu()
    expect(screen.getByTestId('remove-btn')).toHaveAttribute('aria-disabled', 'true')
  })

  it('disables the block item while a block runs', async () => {
    render(<FriendItem {...defaults} blockPending={true} />)
    await openMenu()
    expect(screen.getByTestId('block-btn')).toHaveAttribute('aria-disabled', 'true')
  })

  it('renders the avatar the friends list carries', () => {
    render(<FriendItem {...defaults} />)
    expect(screen.getByTestId('avatar-f1')).toHaveAttribute('src', avatarDataUri(defaults.avatar))
  })

  it('shows online presence dot', () => {
    const { container } = render(<FriendItem {...defaults} online={true} />)
    const dot = container.querySelector('[data-online="true"]')
    expect(dot).toBeInTheDocument()
  })

  it('shows offline presence dot', () => {
    const { container } = render(<FriendItem {...defaults} online={false} />)
    const dot = container.querySelector('[data-online="false"]')
    expect(dot).toBeInTheDocument()
  })

  it('shows what a playing friend plays, with no Watch when it cannot be watched', () => {
    render(<FriendItem {...defaults} playing={{ gameName: 'Root Access' }} />)
    expect(screen.getByTestId('friend-playing')).toHaveTextContent('Playing Root Access')
    expect(screen.getByRole('img', { name: 'Playing Root Access' })).toHaveAttribute(
      'data-playing',
      'true',
    )
    expect(screen.queryByTestId('watch-btn')).not.toBeInTheDocument()
  })

  it('links Watch to the room, reachable by keyboard, and closes the panel', async () => {
    const onWatch = vi.fn()
    render(
      <FriendItem
        {...defaults}
        playing={{ gameName: 'Borderwatch', roomId: 'room-1' }}
        onWatch={onWatch}
      />,
    )
    const watch = screen.getByRole('link', { name: "Watch alice's game (Borderwatch)" })
    expect(watch).toHaveAttribute('href', '/rooms/room-1')
    watch.focus()
    await userEvent.keyboard('{Enter}')
    expect(onWatch).toHaveBeenCalledOnce()
  })

  it('keeps the panel open on a modified click of Watch', () => {
    const onWatch = vi.fn()
    render(
      <FriendItem
        {...defaults}
        playing={{ gameName: 'Borderwatch', roomId: 'room-1' }}
        onWatch={onWatch}
      />,
    )
    fireEvent.click(screen.getByTestId('watch-btn'), { metaKey: true })
    expect(onWatch).not.toHaveBeenCalled()
  })

  it('shows no playing line or Watch for a friend not in a game', () => {
    render(<FriendItem {...defaults} />)
    expect(screen.queryByTestId('friend-playing')).not.toBeInTheDocument()
    expect(screen.queryByTestId('watch-btn')).not.toBeInTheDocument()
  })
})

// ---------------------------------------------------------------------------
// PendingRequestItem
// ---------------------------------------------------------------------------

describe('PendingRequestItem', () => {
  const defaults = {
    requesterId: 'r1',
    username: 'bob',
    avatar: defaultAvatarSpec('requester-face'),
    onAccept: vi.fn(),
    onDecline: vi.fn(),
    pending: false,
  }

  it('renders username', () => {
    render(<PendingRequestItem {...defaults} />)
    expect(screen.getByTestId('pending-r1')).toBeInTheDocument()
    expect(screen.getByText('bob')).toBeInTheDocument()
  })

  it('renders the avatar the pending list carries', () => {
    render(<PendingRequestItem {...defaults} />)
    expect(screen.getByTestId('avatar-r1')).toHaveAttribute('src', avatarDataUri(defaults.avatar))
  })

  it('calls onAccept when accept button clicked', () => {
    const onAccept = vi.fn()
    render(<PendingRequestItem {...defaults} onAccept={onAccept} />)
    fireEvent.click(screen.getByTestId('accept-btn'))
    expect(onAccept).toHaveBeenCalledWith('r1')
  })

  it('calls onDecline when decline button clicked', () => {
    const onDecline = vi.fn()
    render(<PendingRequestItem {...defaults} onDecline={onDecline} />)
    fireEvent.click(screen.getByTestId('decline-btn'))
    expect(onDecline).toHaveBeenCalledWith('r1')
  })

  it('disables both buttons when pending', () => {
    render(<PendingRequestItem {...defaults} pending={true} />)
    expect(screen.getByTestId('accept-btn')).toBeDisabled()
    expect(screen.getByTestId('decline-btn')).toBeDisabled()
  })

  it('labels Accept and Decline in the player language', async () => {
    await i18n.changeLanguage('es')
    render(<PendingRequestItem {...defaults} />)
    expect(screen.getByTestId('accept-btn')).toHaveTextContent('Aceptar')
    expect(screen.getByTestId('decline-btn')).toHaveTextContent('Rechazar')
  })

  afterEach(async () => {
    await i18n.changeLanguage('en')
  })

  it('renders the requester avatar', () => {
    const { container } = render(<PendingRequestItem {...defaults} />)
    const img = container.querySelector('img')
    expect(img?.getAttribute('src')).toMatch(/^data:image\/svg\+xml/)
  })
})
