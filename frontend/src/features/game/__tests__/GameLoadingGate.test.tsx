import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/lib/api'
import { useRoomStore } from '@/stores/roomStore'
import { GameLoadingGate } from '../GameLoadingGate'

const mockGetSession = vi.fn()
const mockNavigate = vi.fn()

vi.mock('@/lib/api/sessions', () => ({
  sessions: { get: (...args: unknown[]) => mockGetSession(...args) },
}))

vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => mockNavigate,
}))

function renderGate() {
  const qc = new QueryClient({ defaultOptions: { queries: { retryDelay: 0 } } })
  return render(
    <QueryClientProvider client={qc}>
      <GameLoadingGate sessionId='session-1' onReady={vi.fn()} onTimeout={vi.fn()} />
    </QueryClientProvider>,
  )
}

describe('GameLoadingGate', () => {
  beforeEach(() => {
    mockGetSession.mockReset()
    mockNavigate.mockReset()
  })

  it.each([
    [403, 'forbidden'],
    [404, 'not_found'],
    [503, 'unavailable'],
  ])('shows the session load error for a %i', async (status, kind) => {
    mockGetSession.mockRejectedValue(new ApiError(status, 'refused'))

    renderGate()

    expect(await screen.findByTestId('session-load-error')).toHaveAttribute('data-kind', kind)
  })

  it('leaves the room and goes to the lobby from the error', async () => {
    const leaveRoom = vi.fn()
    useRoomStore.setState({ leaveRoom })
    mockGetSession.mockRejectedValue(new ApiError(403, 'forbidden'))

    renderGate()
    fireEvent.click(await screen.findByTestId('session-load-error-lobby'))

    expect(leaveRoom).toHaveBeenCalledTimes(1)
    expect(mockNavigate).toHaveBeenCalledWith({ to: '/', replace: true })
  })
})
