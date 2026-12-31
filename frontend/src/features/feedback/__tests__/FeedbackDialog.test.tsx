import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/lib/api'
import { createFeedbackRequestSchema } from '@/lib/schema-generated.zod'
import { FeedbackDialog } from '../FeedbackDialog'

const { mockFeedback, routeState } = vi.hoisted(() => ({
  mockFeedback: { send: vi.fn() },
  routeState: { routeId: '/profile/$playerId' as string | undefined },
}))

vi.mock('../api', () => ({ feedback: mockFeedback }))
vi.mock('@tanstack/react-router', () => ({
  useRouterState: ({ select }: { select: (s: unknown) => unknown }) =>
    select({ matches: [{ routeId: '__root__' }, { routeId: routeState.routeId }] }),
}))

function renderDialog(onClose = vi.fn()) {
  const client = new QueryClient({ defaultOptions: { mutations: { retry: false } } })
  render(
    <QueryClientProvider client={client}>
      <FeedbackDialog playerId='p-me' onClose={onClose} />
    </QueryClientProvider>,
  )
  return onClose
}

const PNG = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 1, 2, 3])

describe('FeedbackDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    routeState.routeId = '/profile/$playerId'
    mockFeedback.send.mockResolvedValue({})
    URL.createObjectURL = vi.fn(() => 'blob:preview')
    URL.revokeObjectURL = vi.fn()
  })

  it('is a labelled modal dialog with every field labelled', () => {
    renderDialog()
    const dialog = screen.getByRole('dialog', { name: 'Send feedback' })
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    expect(screen.getByLabelText('Category')).toBeInTheDocument()
    expect(screen.getByLabelText('Description')).toBeInTheDocument()
    expect(screen.getByLabelText('Screenshot (optional)')).toBeInTheDocument()
  })

  it('sends a body the request schema accepts, with the route template and version', async () => {
    renderDialog()
    expect(screen.getByTestId('feedback-submit')).toBeDisabled()
    await userEvent.selectOptions(screen.getByLabelText('Category'), 'suggestion')
    await userEvent.type(screen.getByLabelText('Description'), '  Add a rematch button  ')
    await userEvent.click(screen.getByTestId('feedback-submit'))

    await waitFor(() => expect(mockFeedback.send).toHaveBeenCalledTimes(1))
    const [playerId, body] = mockFeedback.send.mock.calls[0]
    expect(playerId).toBe('p-me')
    expect(body).toMatchObject({
      category: 'suggestion',
      description: 'Add a rematch button',
      route: '/profile/$playerId',
    })
    expect(body.screenshot).toBeUndefined()
    expect(createFeedbackRequestSchema.safeParse(body).success).toBe(true)
    expect(await screen.findByTestId('feedback-sent')).toHaveAttribute('role', 'status')
  })

  it('attaches a PNG screenshot as plain base64', async () => {
    renderDialog()
    const file = new File([PNG], 'shot.png', { type: 'image/png' })
    await userEvent.upload(screen.getByTestId('feedback-screenshot'), file)
    expect(screen.getByRole('img', { name: 'Attached screenshot' })).toBeInTheDocument()

    await userEvent.type(screen.getByLabelText('Description'), 'Board froze')
    await userEvent.click(screen.getByTestId('feedback-submit'))
    await waitFor(() => expect(mockFeedback.send).toHaveBeenCalledTimes(1))
    const body = mockFeedback.send.mock.calls[0][1]
    expect(body.screenshot.content_type).toBe('image/png')
    expect(atob(body.screenshot.data).charCodeAt(1)).toBe(0x50)
    expect(createFeedbackRequestSchema.safeParse(body).success).toBe(true)
  })

  it('refuses unsupported and oversized files before sending', async () => {
    renderDialog()
    const input = screen.getByTestId('feedback-screenshot')
    await userEvent.upload(input, new File(['GIF89a'], 'a.gif', { type: 'image/gif' }), {
      applyAccept: false,
    })
    expect(screen.getByRole('alert')).toHaveTextContent('PNG, JPEG or WebP')
    expect(input).toHaveAttribute('aria-invalid', 'true')

    const big = new File([new Uint8Array(1024 * 1024 + 1)], 'big.png', { type: 'image/png' })
    await userEvent.upload(input, big)
    expect(screen.getByRole('alert')).toHaveTextContent('over 1 MB')
    expect(screen.queryByTestId('feedback-attachment')).toBeNull()
  })

  it('sends only the root route when the route id is not a template', async () => {
    routeState.routeId = '/profile/0b7e9c1a'
    renderDialog()
    expect(screen.getByTestId('feedback-context')).toHaveTextContent('page /.')
  })

  it('shows the rate limit inline and keeps the form', async () => {
    mockFeedback.send.mockRejectedValue(new ApiError(429, 'feedback_rate_limited'))
    renderDialog()
    await userEvent.type(screen.getByLabelText('Description'), 'again')
    await userEvent.click(screen.getByTestId('feedback-submit'))
    expect(await screen.findByTestId('feedback-error')).toHaveTextContent('several reports')
    expect(screen.getByLabelText('Description')).toHaveValue('again')
  })
})
