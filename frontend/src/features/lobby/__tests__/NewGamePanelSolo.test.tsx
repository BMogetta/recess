import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { rooms } from '@/features/room/api'
import type { GameInfo } from '@/lib/schema-generated.zod'
import { useAppStore } from '@/stores/store'
import { NewGamePanel } from '../components/NewGamePanel'

const navigate = vi.fn()
vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => navigate,
}))

vi.mock('@unleash/proxy-client-react', () => ({
  useFlag: () => true,
  useFlagsStatus: () => ({ flagsReady: true }),
}))

vi.mock('@/features/room/api', () => ({
  rooms: { create: vi.fn(), join: vi.fn() },
}))

const GAMES: GameInfo[] = [
  {
    id: 'rootaccess',
    name: 'Root Access',
    min_players: 2,
    max_players: 4,
    settings: [],
    solo: true,
  },
  { id: 'borderwatch', name: 'Borderwatch', min_players: 2, max_players: 2, settings: [] },
]

function renderPanel(effectiveGame: string) {
  const qc = new QueryClient({ defaultOptions: { mutations: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <NewGamePanel gameList={GAMES} effectiveGame={effectiveGame} onGameChange={() => {}} />
    </QueryClientProvider>,
  )
}

describe('NewGamePanel solo', () => {
  beforeEach(() => {
    navigate.mockReset()
    vi.mocked(rooms.create).mockReset()
    useAppStore.setState({
      player: { id: 'p1', username: 'alice', role: 'user' } as never,
    })
  })

  it('offers Play solo only for a game with solo play', () => {
    const { unmount } = renderPanel('rootaccess')
    expect(screen.getByTestId('play-solo-btn')).toHaveTextContent('Play solo')
    unmount()
    renderPanel('borderwatch')
    expect(screen.queryByTestId('play-solo-btn')).toBeNull()
    expect(screen.getByTestId('create-room-btn')).toBeInTheDocument()
  })

  it('creates a solo room and opens it', async () => {
    vi.mocked(rooms.create).mockResolvedValue({ room: { id: 'r-solo' } } as never)
    renderPanel('rootaccess')
    fireEvent.click(screen.getByTestId('play-solo-btn'))
    await waitFor(() =>
      expect(navigate).toHaveBeenCalledWith({
        to: '/rooms/$roomId',
        params: { roomId: 'r-solo' },
      }),
    )
    expect(rooms.create).toHaveBeenCalledWith('rootaccess', 'p1', undefined, true)
  })

  it('still creates a table with Create room', async () => {
    vi.mocked(rooms.create).mockResolvedValue({ room: { id: 'r-table' } } as never)
    renderPanel('rootaccess')
    fireEvent.click(screen.getByTestId('create-room-btn'))
    await waitFor(() => expect(navigate).toHaveBeenCalled())
    expect(rooms.create).toHaveBeenCalledWith('rootaccess', 'p1', undefined, false)
  })
})
