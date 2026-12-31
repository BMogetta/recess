import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Feedback } from '@/lib/schema-generated.zod'
import { FeedbackTab } from '../components/FeedbackTab'

const { mockToast, mockFeedback } = vi.hoisted(() => ({
  mockToast: { showError: vi.fn(), showWarning: vi.fn(), showInfo: vi.fn() },
  mockFeedback: {
    list: vi.fn(),
    setStatus: vi.fn(),
    screenshotUrl: (id: string) => `/api/v1/admin/feedback/${id}/screenshot`,
  },
}))

vi.mock('@/ui/Toast', () => ({ useToast: () => mockToast }))
vi.mock('@/features/feedback/api', () => ({ feedback: mockFeedback, FEEDBACK_PAGE_SIZE: 50 }))

const ITEMS: Feedback[] = [
  {
    id: 'f1',
    player_id: 'p1',
    category: 'bug',
    description: 'Board froze after reconnect',
    app_version: '1.8.2',
    route: '/game/$sessionId',
    has_screenshot: true,
    status: 'new',
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
  {
    id: 'f2',
    player_id: 'p2',
    category: 'suggestion',
    description: 'Rematch button',
    app_version: '1.8.2',
    route: '/',
    has_screenshot: false,
    status: 'new',
    created_at: '2026-11-30T00:00:00Z',
    updated_at: '2026-11-30T00:00:00Z',
  },
]

function renderTab() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={client}>
      <FeedbackTab />
    </QueryClientProvider>,
  )
}

describe('FeedbackTab', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockFeedback.list.mockResolvedValue(ITEMS)
    mockFeedback.setStatus.mockResolvedValue(undefined)
  })

  it('lists new feedback by default', async () => {
    renderTab()
    await waitFor(() => expect(screen.getByTestId('feedback-table')).toBeInTheDocument())
    expect(mockFeedback.list).toHaveBeenCalledWith('new', 0, 50)
    expect(screen.getByText('Board froze after reconnect')).toBeInTheDocument()
    expect(screen.getByTestId('feedback-filter-new')).toHaveAttribute('aria-pressed', 'true')
  })

  it('lists every status with the all filter', async () => {
    renderTab()
    await waitFor(() => expect(screen.getByTestId('feedback-table')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('feedback-filter-all'))
    await waitFor(() => expect(mockFeedback.list).toHaveBeenLastCalledWith(undefined, 0, 50))
  })

  it('shows the empty state', async () => {
    mockFeedback.list.mockResolvedValue([])
    renderTab()
    await waitFor(() => expect(screen.getByTestId('feedback-empty')).toBeInTheDocument())
  })

  it('opens the detail with the screenshot and marks it closed', async () => {
    renderTab()
    await waitFor(() => expect(screen.getByTestId('feedback-open-f1')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('feedback-open-f1'))
    expect(screen.getByTestId('feedback-detail')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Feedback' })).toHaveFocus()
    expect(screen.getByRole('img', { name: /Screenshot attached by the player/ })).toHaveAttribute(
      'src',
      '/api/v1/admin/feedback/f1/screenshot',
    )
    expect(screen.queryByTestId('feedback-mark-new')).toBeNull()
    fireEvent.click(screen.getByTestId('feedback-mark-closed'))
    await waitFor(() => expect(mockFeedback.setStatus).toHaveBeenCalledWith('f1', 'closed'))
    // The open entry stays and reflects the new status.
    await waitFor(() => expect(screen.getByTestId('feedback-mark-new')).toBeInTheDocument())
    expect(screen.getByTestId('feedback-status')).toHaveTextContent('closed')
    expect(screen.getByRole('heading', { name: 'Feedback' })).toHaveFocus()

    // Back returns focus to the entry it opened.
    fireEvent.click(screen.getByRole('button', { name: 'Back' }))
    await waitFor(() => expect(screen.getByTestId('feedback-open-f1')).toHaveFocus())
  })

  it('disables the status buttons while a change is in flight', async () => {
    let finish: () => void = () => {}
    mockFeedback.setStatus.mockReturnValue(
      new Promise<void>(r => {
        finish = r
      }),
    )
    renderTab()
    await waitFor(() => expect(screen.getByTestId('feedback-open-f1')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('feedback-open-f1'))
    fireEvent.click(screen.getByTestId('feedback-mark-seen'))
    expect(screen.getByTestId('feedback-mark-closed')).toBeDisabled()
    fireEvent.click(screen.getByTestId('feedback-mark-closed'))
    expect(mockFeedback.setStatus).toHaveBeenCalledTimes(1)
    finish()
    await waitFor(() => expect(screen.getByTestId('feedback-mark-closed')).toBeEnabled())
  })

  it('loads the next page while a full page came back', async () => {
    const page = Array.from({ length: 50 }, (_, i) => ({ ...ITEMS[1], id: `p${i}` }))
    mockFeedback.list.mockResolvedValueOnce(page).mockResolvedValueOnce([ITEMS[0]])
    renderTab()
    await waitFor(() => expect(screen.getByTestId('feedback-load-more')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('feedback-load-more'))
    await waitFor(() => expect(screen.getByTestId('feedback-open-f1')).toBeInTheDocument())
    expect(mockFeedback.list).toHaveBeenLastCalledWith('new', 50, 50)
    expect(screen.queryByTestId('feedback-load-more')).toBeNull()
  })

  it('reports a failed status change', async () => {
    mockFeedback.setStatus.mockRejectedValue(new Error('boom'))
    renderTab()
    await waitFor(() => expect(screen.getByTestId('feedback-open-f2')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('feedback-open-f2'))
    expect(screen.queryByRole('img')).toBeNull()
    fireEvent.click(screen.getByTestId('feedback-mark-seen'))
    await waitFor(() => expect(mockToast.showError).toHaveBeenCalled())
  })
})
