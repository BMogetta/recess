import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { defaultAvatarSpec } from '@/ui/avatar'
import { avatarDataUri } from '@/ui/avatar/renderAvatar'
import { ProfileHeader } from '../components/ProfileHeader'

describe('ProfileHeader', () => {
  it('renders username and bio', () => {
    render(
      <ProfileHeader playerId='p1' username='alice' bio='I love board games' isLoading={false} />,
    )
    expect(screen.getByText('alice')).toBeInTheDocument()
    expect(screen.getByText('I love board games')).toBeInTheDocument()
  })

  it('renders the saved avatar spec with an accessible name', () => {
    const spec = defaultAvatarSpec('saved')
    render(<ProfileHeader playerId='p1' username='alice' avatar={spec} isLoading={false} />)
    const img = screen.getByRole('img', { name: 'Avatar of alice' })
    expect(img).toHaveAttribute('src', avatarDataUri(spec))
  })

  it('falls back to the default avatar, never an empty circle', () => {
    render(<ProfileHeader playerId='p1' username='alice' isLoading={false} />)
    expect(screen.getByRole('img', { name: 'Avatar of alice' })).toHaveAttribute(
      'src',
      avatarDataUri(defaultAvatarSpec('p1')),
    )
  })

  it('shows the display name, handle, pronouns, title and favorite game', () => {
    render(
      <ProfileHeader
        playerId='p1'
        username='alice'
        displayName='Alice L.'
        pronouns='she/her'
        title='first_win'
        favoriteGame='borderwatch'
        isLoading={false}
      />,
    )
    expect(screen.getByTestId('profile-username')).toHaveTextContent('Alice L.')
    expect(screen.getByTestId('profile-handle')).toHaveTextContent('@alice')
    expect(screen.getByTestId('profile-pronouns')).toHaveTextContent('she/her')
    expect(screen.getByTestId('profile-title')).toBeInTheDocument()
    expect(screen.getByTestId('profile-favorite-game')).toHaveTextContent('Borderwatch')
  })

  it('offers edit buttons only when handlers are given', () => {
    const { rerender } = render(<ProfileHeader playerId='p1' username='alice' isLoading={false} />)
    expect(screen.queryByTestId('profile-edit-avatar-btn')).toBeNull()
    rerender(
      <ProfileHeader
        playerId='p1'
        username='alice'
        isLoading={false}
        onEditAvatar={() => {}}
        onEditProfile={() => {}}
      />,
    )
    expect(screen.getByTestId('profile-edit-avatar-btn')).toBeInTheDocument()
    expect(screen.getByTestId('profile-edit-btn')).toBeInTheDocument()
  })

  it('renders country when provided', () => {
    render(<ProfileHeader playerId='p1' username='alice' country='AR' isLoading={false} />)
    expect(screen.getByText('AR')).toBeInTheDocument()
  })

  it('shows loading state', () => {
    render(<ProfileHeader playerId='p1' isLoading={true} />)
    expect(screen.getByText('Loading profile...')).toBeInTheDocument()
  })

  it('falls back to playerId prefix when no username', () => {
    render(<ProfileHeader playerId='abcd1234-rest' isLoading={false} />)
    expect(screen.getByText('abcd1234')).toBeInTheDocument()
  })

  it('renders BOT badge with profile when isBot is true', () => {
    render(
      <ProfileHeader
        playerId='bot1'
        username='bot_easy_1'
        isBot={true}
        botProfile='easy'
        isLoading={false}
      />,
    )
    expect(screen.getByTestId('profile-bot-badge')).toBeInTheDocument()
    expect(screen.getByTestId('profile-bot-badge')).toHaveTextContent('easy')
  })

  it('does not render BOT badge when isBot is false', () => {
    render(<ProfileHeader playerId='p1' username='alice' isLoading={false} />)
    expect(screen.queryByTestId('profile-bot-badge')).not.toBeInTheDocument()
  })
})
