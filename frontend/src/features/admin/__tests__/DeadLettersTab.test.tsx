import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { DeadLetterService } from '../api'
import { DeadLettersTab } from '../components/DeadLettersTab'

const { mockToast, mockAdmin } = vi.hoisted(() => ({
  mockToast: { showError: vi.fn(), showWarning: vi.fn(), showInfo: vi.fn() },
  mockAdmin: {
    listDeadLetters: vi.fn(),
    replayDeadLetter: vi.fn(),
    discardDeadLetter: vi.fn(),
  },
}))

vi.mock('@/ui/Toast', () => ({ useToast: () => mockToast }))
vi.mock('@/features/admin/api', () => ({ admin: mockAdmin }))

const SERVICES: DeadLetterService[] = [
  {
    service: 'match-service',
    available: true,
    sources: [
      { kind: 'stream', name: 'player.banned' },
      { kind: 'task', name: 'match' },
    ],
    dead_letters: [
      {
        kind: 'task',
        source: 'match',
        id: 't1',
        type: 'queue:match_expiry',
        error: 'redis down',
        attempts: 3,
        failed_at: new Date(Date.now() - 5 * 60_000).toISOString(),
        payload: '{"match_id":"m1"}',
      },
    ],
  },
  { service: 'auth-service', available: false, sources: [], dead_letters: [] },
]

describe('DeadLettersTab', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockAdmin.listDeadLetters.mockResolvedValue({ services: SERVICES })
    mockAdmin.replayDeadLetter.mockResolvedValue(undefined)
    mockAdmin.discardDeadLetter.mockResolvedValue(undefined)
  })

  it('lists dead letters per service with type, error, attempts and age', async () => {
    render(<DeadLettersTab />)
    await waitFor(() => expect(screen.getByTestId('deadletter-t1')).toBeInTheDocument())
    const item = screen.getByTestId('deadletter-t1')
    expect(item).toHaveTextContent('queue:match_expiry')
    expect(item).toHaveTextContent('redis down')
    expect(item).toHaveTextContent('3')
    expect(item).toHaveTextContent('5 min ago')
    expect(screen.getByTestId('deadletters-service-match-service')).toHaveTextContent(
      'player.banned',
    )
  })

  it('marks a service that did not answer as unavailable', async () => {
    render(<DeadLettersTab />)
    await waitFor(() =>
      expect(screen.getByTestId('deadletters-unavailable-auth-service')).toBeInTheDocument(),
    )
  })

  it('shows the payload on demand', async () => {
    render(<DeadLettersTab />)
    await waitFor(() => expect(screen.getByTestId('deadletter-t1')).toBeInTheDocument())
    expect(screen.getByText('{"match_id":"m1"}')).not.toBeVisible()
    fireEvent.click(screen.getByTestId('deadletter-payload-toggle-t1'))
    expect(screen.getByText('{"match_id":"m1"}')).toBeVisible()
  })

  it('replays after confirmation and refreshes the list', async () => {
    render(<DeadLettersTab />)
    await waitFor(() => expect(screen.getByTestId('deadletter-t1')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('deadletter-replay-t1'))
    const dialog = screen.getByRole('alertdialog', { name: 'Replay this dead letter?' })
    expect(dialog).toHaveTextContent('The task goes back to its queue.')
    expect(mockAdmin.replayDeadLetter).not.toHaveBeenCalled()
    fireEvent.click(screen.getByTestId('deadletter-confirm-confirm'))
    await waitFor(() =>
      expect(mockAdmin.replayDeadLetter).toHaveBeenCalledWith({
        service: 'match-service',
        kind: 'task',
        source: 'match',
        id: 't1',
      }),
    )
    await waitFor(() => expect(mockAdmin.listDeadLetters).toHaveBeenCalledTimes(2))
    expect(mockToast.showInfo).toHaveBeenCalled()
  })

  it('says a replayed stream event runs its service handler again', async () => {
    mockAdmin.listDeadLetters.mockResolvedValue({
      services: [
        {
          service: 'rating-service',
          available: true,
          sources: [{ kind: 'stream', name: 'game.session.finished' }],
          dead_letters: [
            {
              kind: 'stream',
              source: 'game.session.finished',
              id: 's1',
              type: 'game.session.finished',
              error: 'db down',
              attempts: 5,
              payload: '{}',
            },
          ],
        },
      ],
    })
    render(<DeadLettersTab />)
    await waitFor(() => expect(screen.getByTestId('deadletter-s1')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('deadletter-replay-s1'))
    expect(screen.getByRole('alertdialog')).toHaveTextContent(
      'rating-service runs its handler on this event again.',
    )
    expect(screen.getByTestId('deadletter-confirm-confirm')).toHaveClass('btn-primary')
  })

  it('discards after confirmation', async () => {
    render(<DeadLettersTab />)
    await waitFor(() => expect(screen.getByTestId('deadletter-t1')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('deadletter-discard-t1'))
    expect(
      screen.getByRole('alertdialog', { name: 'Discard this dead letter?' }),
    ).toHaveTextContent('It is deleted without being processed.')
    expect(screen.getByTestId('deadletter-confirm-confirm')).toHaveClass('btn-danger')
    fireEvent.click(screen.getByTestId('deadletter-confirm-confirm'))
    await waitFor(() => expect(mockAdmin.discardDeadLetter).toHaveBeenCalled())
    expect(mockAdmin.replayDeadLetter).not.toHaveBeenCalled()
  })

  it('does nothing when the confirmation is cancelled', async () => {
    render(<DeadLettersTab />)
    await waitFor(() => expect(screen.getByTestId('deadletter-t1')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('deadletter-discard-t1'))
    fireEvent.click(screen.getByTestId('deadletter-confirm-cancel'))
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    expect(mockAdmin.discardDeadLetter).not.toHaveBeenCalled()
    expect(mockAdmin.listDeadLetters).toHaveBeenCalledTimes(1)
  })

  it('reports a failed replay', async () => {
    mockAdmin.replayDeadLetter.mockRejectedValue(new Error('replay failed'))
    render(<DeadLettersTab />)
    await waitFor(() => expect(screen.getByTestId('deadletter-t1')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('deadletter-replay-t1'))
    fireEvent.click(screen.getByTestId('deadletter-confirm-confirm'))
    await waitFor(() => expect(mockToast.showError).toHaveBeenCalled())
  })
})
