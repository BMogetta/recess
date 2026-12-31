import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Player } from '@/lib/schema-generated.zod'
import { PlayersTab } from '../components/PlayersTab'

const { mockToast, mockAdmin } = vi.hoisted(() => ({
  mockToast: { showError: vi.fn(), showWarning: vi.fn(), showInfo: vi.fn() },
  mockAdmin: {
    listPlayers: vi.fn(),
    setRole: vi.fn(),
  },
}))

vi.mock('@/ui/Toast', () => ({ useToast: () => mockToast }))
vi.mock('@/features/admin/api', () => ({ admin: mockAdmin }))

const PLAYERS: Player[] = [
  {
    id: 'p1',
    username: 'alice',
    role: 'player',
    is_bot: false,
    created_at: '2025-01-01T00:00:00Z',
  },
  { id: 'p2', username: 'bob', role: 'manager', is_bot: false, created_at: '2025-01-02T00:00:00Z' },
  { id: 'p3', username: 'admin', role: 'owner', is_bot: false, created_at: '2025-01-03T00:00:00Z' },
]

describe('PlayersTab', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockAdmin.listPlayers.mockResolvedValue(PLAYERS)
  })

  it('renders player table', async () => {
    render(<PlayersTab callerRole='owner' callerID='p3' />)
    await waitFor(() => expect(screen.getByTestId('players-table')).toBeInTheDocument())
    expect(screen.getByText('alice')).toBeInTheDocument()
    expect(screen.getByText('bob')).toBeInTheDocument()
  })

  it('shows "you" badge for the caller', async () => {
    render(<PlayersTab callerRole='owner' callerID='p3' />)
    await waitFor(() => expect(screen.getByText('you')).toBeInTheDocument())
  })

  it('shows role select for owners, not for managers', async () => {
    const { unmount } = render(<PlayersTab callerRole='owner' callerID='p3' />)
    await waitFor(() => expect(screen.getByTestId('players-table')).toBeInTheDocument())
    expect(screen.getByTestId('role-select-p1')).toBeInTheDocument()
    unmount()

    mockAdmin.listPlayers.mockResolvedValue(PLAYERS)
    render(<PlayersTab callerRole='manager' callerID='p2' />)
    await waitFor(() => expect(screen.getByTestId('players-table')).toBeInTheDocument())
    expect(screen.queryByTestId('role-select-p1')).not.toBeInTheDocument()
  })

  it('asks for a reason before changing a role', async () => {
    mockAdmin.setRole.mockResolvedValue(undefined)
    render(<PlayersTab callerRole='owner' callerID='p3' />)
    await waitFor(() => expect(screen.getByTestId('role-select-p1')).toBeInTheDocument())

    fireEvent.change(screen.getByTestId('role-select-p1'), { target: { value: 'manager' } })
    expect(screen.getByTestId('reason-dialog')).toBeInTheDocument()
    expect(mockAdmin.setRole).not.toHaveBeenCalled()

    fireEvent.change(screen.getByTestId('reason-input'), { target: { value: 'Runs tournaments' } })
    fireEvent.click(screen.getByTestId('reason-confirm'))
    await waitFor(() =>
      expect(mockAdmin.setRole).toHaveBeenCalledWith('p1', 'manager', 'Runs tournaments'),
    )
    await waitFor(() => expect(screen.queryByTestId('reason-dialog')).not.toBeInTheDocument())
  })

  it('cancelling the reason dialog keeps the role', async () => {
    render(<PlayersTab callerRole='owner' callerID='p3' />)
    await waitFor(() => expect(screen.getByTestId('role-select-p1')).toBeInTheDocument())
    const before = (screen.getByTestId('role-select-p1') as HTMLSelectElement).value

    fireEvent.change(screen.getByTestId('role-select-p1'), { target: { value: 'manager' } })
    fireEvent.click(screen.getByTestId('reason-cancel'))
    expect(mockAdmin.setRole).not.toHaveBeenCalled()
    expect((screen.getByTestId('role-select-p1') as HTMLSelectElement).value).toBe(before)
  })

  it('shows toast on error', async () => {
    mockAdmin.listPlayers.mockRejectedValue({ status: 500, message: 'Server error' })
    render(<PlayersTab callerRole='owner' callerID='p3' />)
    await waitFor(() => expect(mockToast.showError).toHaveBeenCalled())
  })
})
