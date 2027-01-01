import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ME, ROOM_ID, setRoomScenario } from '@/features/devtools/page-preview/fixtures'
import { installMockServer } from '@/features/devtools/page-preview/mockServer'
import { bots } from '@/features/room/api'
import { useRoomStore } from '@/stores/roomStore'
import { useAppStore } from '@/stores/store'
import { Room } from '../Room'

const toast = vi.hoisted(() => ({ showInfo: vi.fn(), showError: vi.fn() }))

vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => vi.fn(),
}))

vi.mock('@/ui/Toast', () => ({
  useToast: () => toast,
}))

// The dev page preview's mock backend serves the room, the game list and the
// bot profiles; `bots.add` is replaced per test.
let restore: () => void

function renderRoom() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <Room roomId={ROOM_ID} />
    </QueryClientProvider>,
  )
}

const ADDED = {
  id: 'bot-new',
  username: 'bot:hard:1',
  is_bot: true,
} as unknown as Awaited<ReturnType<typeof bots.add>>

beforeEach(() => {
  restore = installMockServer()
  useAppStore.setState({ player: ME })
})

afterEach(() => {
  restore()
  vi.restoreAllMocks()
  toast.showError.mockClear()
  setRoomScenario('host')
  useRoomStore.setState({ view: null, settings: {} })
})

async function pickFromSeat(index: number, profile: string) {
  const trigger = await screen.findByTestId(`empty-seat-add-bot-${index}-trigger`)
  await userEvent.click(trigger)
  await userEvent.click(await screen.findByTestId(`empty-seat-${index}-bot-${profile}`))
}

describe('Room page, bots from an empty seat', () => {
  it('adds the chosen profile, refreshes the room and keeps focus off <body>', async () => {
    // The room fills with the new bot: the seat that held focus unmounts.
    const add = vi.spyOn(bots, 'add').mockImplementation(async () => {
      setRoomScenario('full')
      return ADDED
    })
    setRoomScenario('host')
    renderRoom()

    await pickFromSeat(0, 'hard')

    expect(add).toHaveBeenCalledExactlyOnceWith(ROOM_ID, ME.id, 'hard')
    await waitFor(() => expect(screen.queryByTestId('empty-seat-0')).toBeNull())
    // No empty seat is left: focus goes to the toolbar Add Bot button.
    await waitFor(() => expect(screen.getByTestId('toolbar-bot')).toHaveFocus())
  })

  it('moves focus to the first remaining empty seat when more are left', async () => {
    const add = vi.spyOn(bots, 'add').mockImplementation(async () => {
      setRoomScenario('host')
      return ADDED
    })
    setRoomScenario('alone')
    renderRoom()

    // Seat 2 of 3 empty seats; after the refresh only one empty seat is left.
    await pickFromSeat(2, 'easy')

    expect(add).toHaveBeenCalledExactlyOnceWith(ROOM_ID, ME.id, 'easy')
    await waitFor(() => expect(screen.queryByTestId('empty-seat-2')).toBeNull())
    await waitFor(() => expect(screen.getByTestId('empty-seat-add-bot-0-trigger')).toHaveFocus())
  })

  it('shows the error in a toast and keeps the seat when the add fails', async () => {
    const add = vi.spyOn(bots, 'add').mockRejectedValue(new Error('room is full'))
    setRoomScenario('host')
    renderRoom()

    await pickFromSeat(0, 'medium')

    expect(add).toHaveBeenCalledExactlyOnceWith(ROOM_ID, ME.id, 'medium')
    await waitFor(() => expect(toast.showError).toHaveBeenCalledTimes(1))
    expect(screen.getByTestId('empty-seat-0')).toBeInTheDocument()
    expect(screen.getByTestId('empty-seat-add-bot-0-trigger')).not.toHaveAttribute('aria-busy')
  })
})
