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
  queue: {
    join: vi.fn(),
    leave: vi.fn(),
    accept: vi.fn(),
    decline: vi.fn(),
    cooldown: vi.fn(),
  },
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
    vi.mocked(queue.cooldown).mockResolvedValue({ retry_after_secs: 0 })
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
    vi.mocked(queue.cooldown).mockResolvedValue({ retry_after_secs: 0 })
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

  it('keeps match_found when it arrives before the join answer', async () => {
    let answer: (v: { estimated_wait_secs: number | null }) => void = () => {}
    vi.mocked(queue.join).mockReturnValue(
      new Promise(resolve => {
        answer = resolve
      }),
    )
    renderPanel()
    openRanked()
    fireEvent.click(screen.getByTestId('find-match-btn'))
    await waitFor(() => expect(queue.join).toHaveBeenCalled())

    act(() => useQueueStore.getState().setMatchFound('m1'))
    await act(async () => answer({ estimated_wait_secs: 30 }))

    expect(useQueueStore.getState().queueStatus).toBe(QueueStatus.MatchFound)
    expect(screen.getByTestId('match-found')).toBeInTheDocument()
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

describe('NewGamePanel queue cooldown', () => {
  beforeEach(() => {
    vi.mocked(queue.join).mockReset()
    vi.mocked(queue.cooldown).mockReset()
    useQueueStore.getState().clearQueue()
    useAppStore.setState({
      player: { id: 'p1', username: 'alice', role: 'user' } as never,
    })
  })

  it('shows the no-show cooldown with the time left instead of Find Match', async () => {
    vi.mocked(queue.cooldown).mockResolvedValue({ retry_after_secs: 125, reason: 'no_show' })
    renderPanel()
    openRanked()

    const remaining = await screen.findByTestId('queue-cooldown-remaining')
    expect(remaining.textContent).toMatch(/2:0[45]/)
    expect(remaining.getAttribute('role')).toBe('timer')
    const status = screen.getByRole('status')
    expect(status.getAttribute('aria-live')).toBe('polite')
    expect(status.textContent).toMatch(/ready check/)
    expect(status.contains(remaining)).toBe(true)
    expect(screen.queryByTestId('find-match-btn')).toBeNull()
  })

  it('brings Find Match back once the cooldown ends', async () => {
    vi.mocked(queue.cooldown)
      .mockResolvedValueOnce({ retry_after_secs: 1, reason: 'declines' })
      .mockResolvedValue({ retry_after_secs: 0 })
    renderPanel()
    openRanked()

    await screen.findByTestId('queue-cooldown')
    await waitFor(() => expect(screen.getByTestId('find-match-btn')).toBeTruthy(), {
      timeout: 3000,
    })
  })

  it('asks for the cooldown again when joining is refused with 429', async () => {
    vi.mocked(queue.cooldown)
      .mockResolvedValueOnce({ retry_after_secs: 0 })
      .mockResolvedValue({ retry_after_secs: 120, reason: 'no_show' })
    vi.mocked(queue.join).mockRejectedValue(new ApiError(429, 'queue cooldown active'))
    renderPanel()
    openRanked()
    await waitFor(() => expect(queue.cooldown).toHaveBeenCalledTimes(1))
    fireEvent.click(screen.getByTestId('find-match-btn'))

    expect(await screen.findByTestId('queue-cooldown')).toBeTruthy()
    expect(screen.queryByText(/too many matches/)).toBeNull()
  })

  it('drops the refused join once the cooldown ends', async () => {
    vi.mocked(queue.cooldown)
      .mockResolvedValueOnce({ retry_after_secs: 0 })
      .mockResolvedValueOnce({ retry_after_secs: 1, reason: 'declines' })
      .mockResolvedValue({ retry_after_secs: 0 })
    vi.mocked(queue.join).mockRejectedValue(new ApiError(429, 'queue ban active'))
    renderPanel()
    openRanked()
    await waitFor(() => expect(queue.cooldown).toHaveBeenCalledTimes(1))
    fireEvent.click(screen.getByTestId('find-match-btn'))

    await screen.findByTestId('queue-cooldown')
    await waitFor(() => expect(screen.getByTestId('find-match-btn')).toBeTruthy(), {
      timeout: 3000,
    })
    expect(screen.queryByText(/too many matches/)).toBeNull()
  })
})
