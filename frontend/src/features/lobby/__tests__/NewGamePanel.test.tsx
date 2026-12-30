import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/lib/api'
import { QueueStatus, useQueueStore } from '@/stores/queueStore'
import { useAppStore } from '@/stores/store'
import { queue } from '../api'
import { NewGamePanel } from '../components/NewGamePanel'

vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => vi.fn(),
}))

vi.mock('@unleash/proxy-client-react', () => ({
  useFlag: () => true,
  useFlagsStatus: () => ({ flagsReady: true }),
}))

vi.mock('../api', () => ({
  queue: { join: vi.fn(), leave: vi.fn(), accept: vi.fn(), decline: vi.fn() },
}))

function renderPanel(effectiveGame = 'tictactoe') {
  const qc = new QueryClient({ defaultOptions: { mutations: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <NewGamePanel gameList={[]} effectiveGame={effectiveGame} onGameChange={() => {}} />
    </QueryClientProvider>,
  )
}

function openRanked() {
  fireEvent.click(screen.getByTestId('tab-ranked'))
}

describe('NewGamePanel queue errors', () => {
  beforeEach(() => {
    vi.mocked(queue.join).mockReset()
    vi.mocked(queue.accept).mockReset()
    useQueueStore.getState().clearQueue()
    useAppStore.setState({
      player: { id: 'p1', username: 'alice', role: 'user' } as never,
    })
  })

  it('shows the search when the server says the player is already queued', async () => {
    vi.mocked(queue.join).mockRejectedValue(new ApiError(409, 'already in queue'))
    renderPanel()
    openRanked()
    fireEvent.click(screen.getByTestId('find-match-btn'))

    await waitFor(() => expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.Queued))
    expect(screen.queryByText('already in queue')).toBeNull()
  })

  it('drops the prompt when the proposal is already gone', async () => {
    vi.mocked(queue.accept).mockRejectedValue(
      new ApiError(404, 'match not found or already expired'),
    )
    useQueueStore.getState().setMatchFound('m1')
    renderPanel()
    openRanked()
    fireEvent.click(screen.getByTestId('accept-match-btn'))

    await waitFor(() => expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.Idle))
  })

  it('explains a queue ban', async () => {
    vi.mocked(queue.join).mockRejectedValue(new ApiError(429, 'queue ban active'))
    renderPanel()
    openRanked()
    fireEvent.click(screen.getByTestId('find-match-btn'))

    await waitFor(() => expect(screen.getByText(/too many matches/)).toBeTruthy())
  })
})

describe('NewGamePanel queue status', () => {
  beforeEach(() => {
    vi.mocked(queue.join).mockReset()
    useQueueStore.getState().clearQueue()
    useAppStore.setState({
      player: { id: 'p1', username: 'alice', role: 'user' } as never,
    })
  })

  it('shows the elapsed time and the estimated wait when the server has one', async () => {
    vi.mocked(queue.join).mockResolvedValue({ estimated_wait_secs: 83 })
    renderPanel()
    openRanked()
    fireEvent.click(screen.getByTestId('find-match-btn'))

    expect(await screen.findByTestId('queue-estimate')).toHaveTextContent('01:23')
    expect(screen.getByTestId('queue-elapsed')).toHaveTextContent('00:00')
  })

  it('shows only the elapsed time when the estimate is unknown', async () => {
    vi.mocked(queue.join).mockResolvedValue({ estimated_wait_secs: null })
    renderPanel()
    openRanked()
    fireEvent.click(screen.getByTestId('find-match-btn'))

    expect(await screen.findByTestId('queue-elapsed')).toBeInTheDocument()
    expect(screen.queryByTestId('queue-estimate')).toBeNull()
  })
})

describe('NewGamePanel ranked mode', () => {
  beforeEach(() => {
    useQueueStore.getState().clearQueue()
    useAppStore.setState({
      player: { id: 'p1', username: 'alice', role: 'user' } as never,
    })
  })

  it('offers ranked play on the ranked game only', () => {
    renderPanel('rootaccess')
    expect(screen.queryByTestId('tab-ranked')).toBeNull()
    expect(screen.getByTestId('create-room-btn')).toBeInTheDocument()
  })

  it('keeps a live search open on any game', () => {
    useQueueStore.getState().setQueued(Date.now(), null)
    renderPanel('rootaccess')
    expect(screen.getByTestId('queue-searching')).toBeInTheDocument()
    expect(screen.getByTestId('tab-casual')).toBeDisabled()
  })

  it('opens a match proposal even after switching to casual', () => {
    renderPanel()
    fireEvent.click(screen.getByTestId('tab-casual'))
    act(() => useQueueStore.getState().setMatchFound('m1'))
    expect(screen.getByTestId('accept-match-btn')).toBeInTheDocument()
  })
})
