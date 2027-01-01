import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { players } from '@/lib/api'
import type { PlayerProfile } from '@/lib/schema-generated.zod'
import { Avatar, avatarFromList } from '../Avatar'
import { defaultAvatarSpec } from '../avatarSpec'
import { avatarDataUri } from '../renderAvatar'

function withClient(children: ReactNode) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>
}

afterEach(() => vi.restoreAllMocks())

describe('Avatar', () => {
  it('renders the default avatar of the player without a provider', () => {
    render(<Avatar playerId='p1' />)
    const img = screen.getByTestId('avatar-p1')
    expect(img).toHaveAttribute('src', avatarDataUri(defaultAvatarSpec('p1')))
    // Decorative by default: a visible name sits next to it.
    expect(img).toHaveAttribute('alt', '')
  })

  it('uses the label as its accessible name', () => {
    render(<Avatar playerId='p1' label='Avatar of Alice' />)
    expect(screen.getByRole('img', { name: 'Avatar of Alice' })).toBeInTheDocument()
  })

  it('renders an explicit spec without fetching', () => {
    const spy = vi.spyOn(players, 'profile')
    const spec = defaultAvatarSpec('someone-else')
    render(withClient(<Avatar playerId='p1' spec={spec} />))
    expect(screen.getByTestId('avatar-p1')).toHaveAttribute('src', avatarDataUri(spec))
    expect(spy).not.toHaveBeenCalled()
  })

  it('shows the default without fetching when a list carries no avatar (null)', async () => {
    const spy = vi.spyOn(players, 'profile')
    render(withClient(<Avatar playerId='p1' spec={null} />))
    expect(screen.getByTestId('avatar-p1')).toHaveAttribute(
      'src',
      avatarDataUri(defaultAvatarSpec('p1')),
    )
    // Give a would-be query a tick to start.
    await new Promise(r => setTimeout(r, 0))
    expect(spy).not.toHaveBeenCalled()
  })

  it('avatarFromList maps roster entries to the spec prop', () => {
    const spec = defaultAvatarSpec('x')
    expect(avatarFromList({ avatar: spec })).toBe(spec)
    expect(avatarFromList({ avatar: null })).toBeNull()
    expect(avatarFromList({})).toBeNull()
    expect(avatarFromList(undefined)).toBeUndefined()
  })

  it('shows the saved avatar from the profile once it loads', async () => {
    const saved = defaultAvatarSpec('saved-face')
    vi.spyOn(players, 'profile').mockResolvedValue({
      player_id: 'p1',
      username: 'alice',
      is_bot: false,
      avatar: saved,
      updated_at: '2026-01-01T00:00:00Z',
    } as PlayerProfile)

    render(withClient(<Avatar playerId='p1' />))
    // Default first, so there is never an empty circle.
    expect(screen.getByTestId('avatar-p1')).toHaveAttribute(
      'src',
      avatarDataUri(defaultAvatarSpec('p1')),
    )
    await waitFor(() =>
      expect(screen.getByTestId('avatar-p1')).toHaveAttribute('src', avatarDataUri(saved)),
    )
  })

  it('shows the empty circle until the renderer chunk loads, then the avatar', async () => {
    // The test setup preloads the renderer; fresh modules start without it.
    vi.resetModules()
    const { Avatar: FreshAvatar } = await import('../Avatar')
    render(<FreshAvatar playerId='p1' spec={null} />)
    expect(screen.getByTestId('avatar-p1')).not.toHaveAttribute('src')
    await waitFor(() =>
      expect(screen.getByTestId('avatar-p1')).toHaveAttribute(
        'src',
        avatarDataUri(defaultAvatarSpec('p1')),
      ),
    )
    vi.resetModules()
  })

  it('keeps the default when the profile request fails', async () => {
    const spy = vi.spyOn(players, 'profile').mockRejectedValue(new Error('boom'))
    render(withClient(<Avatar playerId='p1' />))
    await waitFor(() => expect(spy).toHaveBeenCalled())
    expect(screen.getByTestId('avatar-p1')).toHaveAttribute(
      'src',
      avatarDataUri(defaultAvatarSpec('p1')),
    )
  })
})
