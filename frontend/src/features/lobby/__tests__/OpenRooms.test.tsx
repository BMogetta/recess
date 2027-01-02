import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { RoomView } from '@/lib/api'
import { useAppStore } from '@/stores/store'
import { OpenRooms } from '../components/OpenRooms'

const { list, join, navigate } = vi.hoisted(() => ({
  list: vi.fn(),
  join: vi.fn(),
  navigate: vi.fn(),
}))

vi.mock('@/features/room/api', () => ({ rooms: { list, join } }))
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => navigate }))

function makeView(seatedId: string): RoomView {
  const now = new Date().toISOString()
  return {
    room: {
      id: 'room-1',
      code: 'ABC123',
      game_id: 'tictactoe',
      owner_id: seatedId,
      status: 'waiting',
      max_players: 2,
      created_at: now,
      updated_at: now,
    },
    players: [
      {
        id: seatedId,
        username: 'alice',
        role: 'player',
        is_bot: false,
        created_at: now,
        seat: 0,
        joined_at: now,
      },
    ],
    settings: {},
  }
}

function renderRooms(view: RoomView) {
  list.mockResolvedValue({ items: [view], total: 1 })
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={qc}>
      <OpenRooms />
    </QueryClientProvider>,
  )
}

describe('OpenRooms join', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useAppStore.setState({
      player: {
        id: 'me',
        username: 'me',
        role: 'player',
        is_bot: false,
        created_at: new Date().toISOString(),
      },
    })
  })

  it('takes a seat by code before opening the room', async () => {
    const view = makeView('owner')
    join.mockResolvedValue(view)
    renderRooms(view)
    fireEvent.click(await screen.findByText('Join →'))
    await waitFor(() => expect(navigate).toHaveBeenCalled())
    expect(join).toHaveBeenCalledWith('ABC123')
    expect(navigate).toHaveBeenCalledWith({ to: '/rooms/$roomId', params: { roomId: 'room-1' } })
  })

  it('only opens the room when the player is already seated', async () => {
    renderRooms(makeView('me'))
    fireEvent.click(await screen.findByText('Join →'))
    await waitFor(() => expect(navigate).toHaveBeenCalled())
    expect(join).not.toHaveBeenCalled()
  })
})
