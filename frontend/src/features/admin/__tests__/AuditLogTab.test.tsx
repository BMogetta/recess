import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { AuditLog } from '../api'
import { AuditLogTab } from '../components/AuditLogTab'

const { mockToast, mockAdmin } = vi.hoisted(() => ({
  mockToast: { showError: vi.fn(), showWarning: vi.fn(), showInfo: vi.fn() },
  mockAdmin: {
    listAuditLogs: vi.fn(),
  },
}))

vi.mock('@/ui/Toast', () => ({ useToast: () => mockToast }))
vi.mock('@/features/admin/api', () => ({ admin: mockAdmin }))

const LOGS: AuditLog[] = [
  {
    id: 'log1',
    actor_id: 'actor-aaa-bbb',
    action: 'ban_issued',
    target_type: 'player',
    target_id: 'target-ccc-ddd',
    reason: 'Spam after two warnings',
    service: 'user-service',
    created_at: '2025-01-15T10:00:00Z',
  },
  {
    id: 'log2',
    actor_id: 'actor-eee-fff',
    action: 'email_added',
    target_type: 'allowed_email',
    target_id: 'target-ggg-hhh',
    service: 'user-service',
    created_at: '2025-01-14T09:00:00Z',
  },
]

describe('AuditLogTab', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockAdmin.listAuditLogs.mockResolvedValue(LOGS)
  })

  it('renders audit log table', async () => {
    render(<AuditLogTab />)
    await waitFor(() => expect(screen.getByTestId('audit-table')).toBeInTheDocument())
    expect(screen.getByTestId('audit-row-log1')).toBeInTheDocument()
    expect(screen.getByTestId('audit-row-log2')).toBeInTheDocument()
  })

  it('shows empty state when no logs', async () => {
    mockAdmin.listAuditLogs.mockResolvedValue([])
    render(<AuditLogTab />)
    await waitFor(() => expect(screen.getByTestId('audit-empty')).toBeInTheDocument())
  })

  it('filters by action', async () => {
    render(<AuditLogTab />)
    await waitFor(() => expect(screen.getByTestId('audit-table')).toBeInTheDocument())

    fireEvent.change(screen.getByTestId('audit-filter-action'), {
      target: { value: 'ban_issued' },
    })

    await waitFor(() =>
      expect(mockAdmin.listAuditLogs).toHaveBeenCalledWith(
        expect.objectContaining({ action: 'ban_issued', offset: 0 }),
      ),
    )
  })

  it('filters by service', async () => {
    render(<AuditLogTab />)
    await waitFor(() => expect(screen.getByTestId('audit-table')).toBeInTheDocument())

    fireEvent.change(screen.getByTestId('audit-filter-service'), {
      target: { value: 'game-server' },
    })

    await waitFor(() =>
      expect(mockAdmin.listAuditLogs).toHaveBeenCalledWith(
        expect.objectContaining({ service: 'game-server', offset: 0 }),
      ),
    )
  })

  it('shows the service of each row', async () => {
    mockAdmin.listAuditLogs.mockResolvedValue([
      { ...LOGS[0], id: 'log3', service: 'chat-service', action: 'message_hidden' },
    ])
    render(<AuditLogTab />)
    await waitFor(() => expect(screen.getByTestId('audit-row-log3')).toBeInTheDocument())
    expect(screen.getByTestId('audit-row-log3')).toHaveTextContent('chat-service')
    expect(screen.getByTestId('audit-row-log3')).toHaveTextContent('message hidden')
  })

  it('filters by target type', async () => {
    render(<AuditLogTab />)
    await waitFor(() => expect(screen.getByTestId('audit-table')).toBeInTheDocument())

    fireEvent.change(screen.getByTestId('audit-filter-target'), {
      target: { value: 'player' },
    })

    await waitFor(() =>
      expect(mockAdmin.listAuditLogs).toHaveBeenCalledWith(
        expect.objectContaining({ target_type: 'player', offset: 0 }),
      ),
    )
  })

  it('shows the reason of each row', async () => {
    render(<AuditLogTab />)
    await waitFor(() => expect(screen.getByTestId('audit-table')).toBeInTheDocument())
    expect(screen.getByTestId('audit-row-log1')).toHaveTextContent('Spam after two warnings')
  })

  it('filters by actor and target ID', async () => {
    const actor = '0f8c5b6e-3b0a-4c43-9a55-7a1f7d3c2b11'
    render(<AuditLogTab />)
    await waitFor(() => expect(screen.getByTestId('audit-table')).toBeInTheDocument())

    fireEvent.change(screen.getByTestId('audit-filter-actor'), { target: { value: actor } })
    fireEvent.change(screen.getByTestId('audit-filter-target-id'), {
      target: { value: ' ban-123 ' },
    })
    await waitFor(() =>
      expect(mockAdmin.listAuditLogs).toHaveBeenCalledWith(
        expect.objectContaining({ actor, target: 'ban-123', offset: 0 }),
      ),
    )
  })

  it('does not query with an actor that is not a player ID', async () => {
    render(<AuditLogTab />)
    await waitFor(() => expect(screen.getByTestId('audit-table')).toBeInTheDocument())
    mockAdmin.listAuditLogs.mockClear()

    fireEvent.change(screen.getByTestId('audit-filter-actor'), { target: { value: 'bob' } })
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('Actor ID'))
    expect(mockAdmin.listAuditLogs).not.toHaveBeenCalled()
    // The previous filter's rows are not left under the invalid filter.
    expect(screen.queryByTestId('audit-table')).not.toBeInTheDocument()
  })

  it('shows the legacy details reason when a row has no reason', async () => {
    mockAdmin.listAuditLogs.mockResolvedValue([
      { ...LOGS[1], id: 'old', reason: undefined, details: { reason: 'stuck game' } },
    ])
    render(<AuditLogTab />)
    await waitFor(() => expect(screen.getByTestId('audit-row-old')).toHaveTextContent('stuck game'))
  })

  it('filters by the actor or target of a row when its ID is clicked', async () => {
    render(<AuditLogTab />)
    await waitFor(() => expect(screen.getByTestId('audit-table')).toBeInTheDocument())

    fireEvent.click(screen.getByTestId('audit-target-log1'))
    await waitFor(() =>
      expect(mockAdmin.listAuditLogs).toHaveBeenCalledWith(
        expect.objectContaining({ target: 'target-ccc-ddd' }),
      ),
    )
    expect(screen.getByTestId('audit-filter-target-id')).toHaveValue('target-ccc-ddd')
  })

  it('paginates with next/prev buttons', async () => {
    // First page: return full page to enable "next"
    const fullPage = Array.from({ length: 50 }, (_, i) => ({
      ...LOGS[0],
      id: `log-${i}`,
    }))
    mockAdmin.listAuditLogs.mockResolvedValue(fullPage)

    render(<AuditLogTab />)
    await waitFor(() => expect(screen.getByTestId('audit-table')).toBeInTheDocument())

    // Prev should be disabled on page 1
    expect(screen.getByTestId('audit-prev')).toBeDisabled()

    // Click next
    fireEvent.click(screen.getByTestId('audit-next'))
    await waitFor(() =>
      expect(mockAdmin.listAuditLogs).toHaveBeenCalledWith(expect.objectContaining({ offset: 50 })),
    )
  })

  it('shows error toast on fetch failure', async () => {
    mockAdmin.listAuditLogs.mockRejectedValue(new Error('Server error'))
    render(<AuditLogTab />)
    await waitFor(() => expect(mockToast.showError).toHaveBeenCalled())
  })

  // The filters must offer the values user-service actually writes, or a
  // filtered query matches nothing.
  it('offers the audit actions and target types the backend writes', async () => {
    render(<AuditLogTab />)
    await waitFor(() => expect(screen.getByTestId('audit-table')).toBeInTheDocument())
    const values = (id: string) =>
      Array.from(screen.getByTestId(id).querySelectorAll('option')).map(o => o.value)
    expect(values('audit-filter-action')).toContain('broadcast_sent')
    expect(values('audit-filter-target')).toEqual(
      expect.arrayContaining(['allowed_email', 'broadcast']),
    )
    expect(values('audit-filter-target')).not.toContain('email')
  })
})
