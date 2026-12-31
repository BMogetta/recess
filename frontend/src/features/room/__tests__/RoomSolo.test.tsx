import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ME, ROOM_ID, setRoomScenario } from '@/features/devtools/page-preview/fixtures'
import { installMockServer } from '@/features/devtools/page-preview/mockServer'
import { useRoomStore } from '@/stores/roomStore'
import { useAppStore } from '@/stores/store'
import { Room } from '../Room'

vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => vi.fn(),
}))

vi.mock('@/ui/Toast', () => ({
  useToast: () => ({ showInfo: vi.fn(), showError: vi.fn() }),
}))

// The dev page preview's mock backend serves the room and game list, so the
// page renders from the same fixtures the preview screenshots use.
let restore: () => void

function renderRoom() {
  const qc = new QueryClient()
  return render(
    <QueryClientProvider client={qc}>
      <Room roomId={ROOM_ID} />
    </QueryClientProvider>,
  )
}

beforeEach(() => {
  restore = installMockServer()
  useAppStore.setState({ player: ME })
})

afterEach(() => {
  restore()
  setRoomScenario('host')
  useRoomStore.setState({ view: null, settings: {} })
})

describe('Room page, solo room', () => {
  it('starts with its one seat and shows none of the table controls', async () => {
    setRoomScenario('solo')
    renderRoom()
    const start = await screen.findByTestId('start-game-btn')
    await waitFor(() => expect(start).toHaveTextContent('Start solo'))
    expect(start).toBeEnabled()
    expect(screen.getByTestId('room-solo-badge')).toBeInTheDocument()
    expect(screen.getByText('1 player')).toBeInTheDocument()
    expect(screen.queryByTestId('room-code')).toBeNull()
    expect(screen.queryByTestId('toolbar-invite')).toBeNull()
    expect(screen.queryByTestId('toolbar-bot')).toBeNull()
    expect(screen.queryByTestId('empty-seat-0')).toBeNull()
  })

  it('can start even when the game list fails to load', async () => {
    setRoomScenario('solo')
    const mocked = window.fetch
    window.fetch = (input, init) => {
      const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
      if (/\/api\/v1\/games$/.test(url)) return Promise.reject(new TypeError('network'))
      return mocked(input, init)
    }
    renderRoom()
    const start = await screen.findByTestId('start-game-btn')
    await waitFor(() => expect(start).toHaveTextContent('Start solo'))
    expect(start).toBeEnabled()
  })

  it('hides the first mover settings and describes visibility as who can watch', async () => {
    setRoomScenario('solo')
    renderRoom()
    const summary = await screen.findByTestId('settings-summary')
    await waitFor(() => expect(within(summary).getByText('Who can watch')).toBeInTheDocument())
    expect(within(summary).queryByText('First move')).toBeNull()
    expect(within(summary).queryByText('Rematch first move')).toBeNull()
    fireEvent.click(screen.getByTestId('toolbar-settings'))
    expect(await screen.findByText(/A solo room never appears in the lobby/)).toBeInTheDocument()
  })
})

describe('Room page, table', () => {
  it('keeps the invite tool, the room code and the two seat minimum', async () => {
    setRoomScenario('alone')
    renderRoom()
    const start = await screen.findByTestId('start-game-btn')
    await waitFor(() => expect(start).toHaveTextContent('Need 1 more player'))
    expect(start).toBeDisabled()
    expect(screen.getByTestId('room-code')).toBeInTheDocument()
    expect(screen.getByTestId('toolbar-invite')).toBeInTheDocument()
    expect(screen.queryByTestId('room-solo-badge')).toBeNull()
  })
})
