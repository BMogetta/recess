import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/lib/i18n'
import { useAppStore } from '@/stores/store'
import { Profile } from '../Profile'

const mockBlock = vi.fn()

vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => vi.fn(),
}))

// Players blocked on the server: a block call adds to it, so the refetch
// after the mutation keeps the profile showing Unblock.
let blockedIds: string[] = []
vi.mock('@/features/friends/api', () => ({
  blocks: {
    list: async () =>
      blockedIds.map(id => ({
        player_id: id,
        username: id,
        avatar: { version: 1, style: 'lorelei', options: {} },
        blocked_at: '2026-12-01T00:00:00Z',
      })),
    block: async (playerId: string, targetId: string) => {
      await mockBlock(playerId, targetId)
      blockedIds = [...blockedIds, targetId]
    },
    unblock: vi.fn(),
  },
}))

vi.mock('@/lib/api', async importOriginal => ({
  ...(await importOriginal<typeof import('@/lib/api')>()),
  players: {
    stats: vi.fn().mockResolvedValue({ games_played: 0, wins: 0, losses: 0, draws: 0 }),
    profile: vi.fn().mockResolvedValue({ player_id: 'p-ada', username: 'ada' }),
    matches: vi.fn().mockResolvedValue({ matches: [], total: 0 }),
    achievements: vi.fn().mockResolvedValue([]),
  },
}))

vi.mock('@/ui/Toast', () => ({
  useToast: () => ({ showInfo: vi.fn(), showError: vi.fn() }),
}))

function renderProfile() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <Profile playerId='p-ada' />
    </QueryClientProvider>,
  )
}

async function blockButton() {
  // The dialog names the player, so wait for the profile to load.
  await screen.findByText('ada', { exact: false })
  return screen.getByTestId('profile-block-btn')
}

describe('Profile block action', () => {
  it('shows no block action until the block list has loaded', async () => {
    let release: () => void = () => {}
    const gate = new Promise<void>(r => {
      release = r
    })
    const { blocks } = await import('@/features/friends/api')
    const list = blocks.list
    blocks.list = async (playerId: string) => {
      await gate
      return list(playerId)
    }
    blockedIds = ['p-ada']
    renderProfile()
    await screen.findByText('ada', { exact: false })
    expect(screen.queryByTestId('profile-block-btn')).toBeNull()
    release()
    expect(await screen.findByTestId('profile-unblock-btn')).toBeInTheDocument()
    blocks.list = list
  })

  it('shows Unblock for a player blocked before the reload', async () => {
    blockedIds = ['p-ada']
    renderProfile()
    expect(await screen.findByTestId('profile-unblock-btn')).toBeInTheDocument()
  })

  beforeEach(() => {
    mockBlock.mockReset().mockResolvedValue({})
    blockedIds = []
    useAppStore.setState({
      player: { id: 'p-me', username: 'me', role: 'player', is_bot: false, created_at: '' },
    })
  })

  afterEach(async () => {
    await i18n.changeLanguage('en')
  })

  it('asks for confirmation before blocking', async () => {
    renderProfile()
    await userEvent.click(await blockButton())
    const dialog = screen.getByRole('alertdialog', { name: 'Block ada?' })
    expect(dialog).toBeInTheDocument()
    expect(mockBlock).not.toHaveBeenCalled()

    await userEvent.click(screen.getByTestId('profile-block-dialog-confirm'))
    await waitFor(() => expect(mockBlock).toHaveBeenCalledWith('p-me', 'p-ada'))
    expect(screen.queryByRole('alertdialog')).toBeNull()
  })

  it('changes nothing when cancelled', async () => {
    renderProfile()
    await userEvent.click(await blockButton())
    await userEvent.click(screen.getByTestId('profile-block-dialog-cancel'))
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(mockBlock).not.toHaveBeenCalled()
    expect(screen.getByTestId('profile-block-btn')).toBeInTheDocument()
  })

  it('works with the keyboard alone', async () => {
    renderProfile()
    const button = await blockButton()
    act(() => button.focus())
    await userEvent.keyboard('{Enter}')
    // Cancel takes the initial focus; Escape cancels and focus goes back.
    expect(screen.getByTestId('profile-block-dialog-cancel')).toHaveFocus()
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(button).toHaveFocus()
    expect(mockBlock).not.toHaveBeenCalled()

    await userEvent.keyboard('{Enter}')
    await userEvent.tab()
    expect(screen.getByTestId('profile-block-dialog-confirm')).toHaveFocus()
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(mockBlock).toHaveBeenCalledWith('p-me', 'p-ada'))
    // Focus lands on the button again, now offering Unblock.
    await waitFor(() => expect(screen.getByTestId('profile-unblock-btn')).toHaveFocus())
  })

  it('asks in Spanish', async () => {
    await i18n.changeLanguage('es')
    renderProfile()
    await userEvent.click(await blockButton())
    expect(screen.getByRole('alertdialog', { name: '¿Bloquear a ada?' })).toBeInTheDocument()
    expect(screen.getByTestId('profile-block-dialog-confirm')).toHaveTextContent('Bloquear')
    expect(screen.getByTestId('profile-block-dialog-cancel')).toHaveTextContent('Cancelar')
  })
})

describe('Profile header stats', () => {
  it('computes the win rate from decided games, not from every game played', async () => {
    const { players } = await import('@/lib/api')
    // 149 games: 143 decided plus 6 solo runs, which count as played only.
    vi.mocked(players.stats).mockResolvedValueOnce({
      player_id: 'p-ada',
      total_games: 149,
      wins: 81,
      losses: 52,
      draws: 7,
      forfeits: 3,
    })
    renderProfile()
    expect(await screen.findByTestId('stats-win-rate')).toHaveTextContent('57%')
    expect(screen.getByTestId('stats-losses')).toHaveTextContent('55')
  })
})
