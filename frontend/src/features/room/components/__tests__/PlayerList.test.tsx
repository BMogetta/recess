import { render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { RoomPlayer } from '@/lib/schema-generated.zod'
import { defaultAvatarSpec } from '@/ui/avatar'
import { avatarDataUri } from '@/ui/avatar/renderAvatar'
import { PlayerList } from '../PlayerList'

vi.mock('@/features/room/api', () => ({
  rooms: {},
  mutes: { mute: vi.fn(), unmute: vi.fn() },
}))

vi.mock('@/features/friends/api', () => ({
  friends: { sendRequest: vi.fn() },
}))

vi.mock('@/ui/Toast', () => ({
  useToast: () => ({ showInfo: vi.fn(), showError: vi.fn() }),
}))

vi.mock('@/stores/store', () => ({
  useAppStore: Object.assign((selector: (s: unknown) => unknown) => selector({}), {
    getState: () => ({ setDmTarget: vi.fn() }),
  }),
}))

vi.mock('@/stores/roomStore', () => ({
  useRoomStore: (selector: (s: unknown) => unknown) =>
    selector({ presenceMap: { p1: true, p2: false } }),
}))

const joined = {
  role: 'player',
  created_at: '2026-01-01T00:00:00Z',
  joined_at: '2026-01-01T00:00:00Z',
} as const

const players: RoomPlayer[] = [
  { id: 'p1', username: 'Alice', is_bot: false, seat: 0, ...joined },
  { id: 'p2', username: 'Bob', is_bot: false, seat: 1, ...joined },
]

const botPlayer: RoomPlayer = { id: 'bot1', username: 'BotCarl', is_bot: true, seat: 2, ...joined }

const baseProps = {
  players,
  maxPlayers: 4,
  ownerId: 'p1',
  currentPlayerId: 'p1',
  isOwner: true,
  mutedIds: new Set<string>(),
  spectatorCount: 0,
  removingBotId: null,
  onMute: vi.fn(),
  onUnmute: vi.fn(),
  onRemoveBot: vi.fn(),
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('PlayerList', () => {
  it('renders each seat with the avatar the room view carries', () => {
    const spec = defaultAvatarSpec('custom-face')
    render(<PlayerList {...baseProps} players={[{ ...players[0], avatar: spec }, players[1]]} />)
    expect(screen.getByTestId('avatar-p1')).toHaveAttribute('src', avatarDataUri(spec))
    // Listed without an avatar: the generated default.
    expect(screen.getByTestId('avatar-p2')).toHaveAttribute(
      'src',
      avatarDataUri(defaultAvatarSpec('p2')),
    )
  })

  it('renders player names', () => {
    render(<PlayerList {...baseProps} />)
    expect(screen.getByText('Alice')).toBeInTheDocument()
    expect(screen.getByText('Bob')).toBeInTheDocument()
  })

  it('shows host badge for owner', () => {
    render(<PlayerList {...baseProps} />)
    expect(screen.getByText(/host/i)).toBeInTheDocument()
  })

  it('marks the host seat with a host badge inside its row', () => {
    render(<PlayerList {...baseProps} />)
    const badge = screen.getByTestId('host-badge')
    expect(badge).toHaveTextContent(/^Host$/)
    expect(screen.getByTestId('player-row-p1')).toContainElement(badge)
  })

  it('shows "you" badge for current player', () => {
    render(<PlayerList {...baseProps} />)
    expect(screen.getByText(/you/i)).toBeInTheDocument()
  })

  it('renders empty slots', () => {
    render(<PlayerList {...baseProps} />)
    // 4 max - 2 players = 2 empty slots
    const waitingTexts = screen.getAllByText(/waiting/i)
    expect(waitingTexts).toHaveLength(2)
  })

  it('shows bot badge and remove button for bot players', () => {
    render(<PlayerList {...baseProps} players={[...players, botPlayer]} />)
    expect(screen.getByRole('img', { name: 'Bot' })).toBeInTheDocument()
    expect(screen.getByTitle(/^Remove /)).toBeInTheDocument()
  })

  it('hides remove bot button for non-owners', () => {
    render(
      <PlayerList
        {...baseProps}
        players={[...players, botPlayer]}
        isOwner={false}
        currentPlayerId='p2'
      />,
    )
    expect(screen.queryByTitle(/^Remove /)).toBeNull()
  })

  it('shows spectator count when > 0', () => {
    render(<PlayerList {...baseProps} spectatorCount={3} />)
    expect(screen.getByTestId('spectator-count')).toHaveTextContent('3 watching')
  })

  it('hides spectator count when 0', () => {
    const { container } = render(<PlayerList {...baseProps} spectatorCount={0} />)
    expect(container.querySelector('[data-testid="spectator-count"]')).toBeNull()
  })

  it('disables remove bot button when bot is being removed', () => {
    render(<PlayerList {...baseProps} players={[...players, botPlayer]} removingBotId='bot1' />)
    expect(screen.getByTitle(/^Remove /)).toBeDisabled()
  })
  it('names the bot in its remove button', () => {
    render(<PlayerList {...baseProps} players={[...players, botPlayer]} />)
    expect(screen.getByRole('button', { name: `Remove ${botPlayer.username}` })).toBeInTheDocument()
  })

  it('offers a bot menu in empty seats only when given seat bots', async () => {
    const onAddBot = vi.fn()
    const { rerender } = render(<PlayerList {...baseProps} />)
    expect(screen.queryByTestId('empty-seat-add-bot-0-trigger')).toBeNull()
    rerender(
      <PlayerList
        {...baseProps}
        seatBots={{
          profiles: [{ ...profile('easy') }, { ...profile('hard') }],
          addingIndex: null,
          onAddBot,
        }}
      />,
    )
    expect(screen.getByTestId('empty-seat-add-bot-0-trigger')).toBeInTheDocument()
    expect(screen.getByTestId('empty-seat-add-bot-1-trigger')).toBeInTheDocument()
  })
})

function profile(name: string) {
  return {
    name,
    iterations: 1,
    determinizations: 1,
    exploration_c: 1,
    aggressiveness: 0,
    risk_aversion: 0,
  }
}
