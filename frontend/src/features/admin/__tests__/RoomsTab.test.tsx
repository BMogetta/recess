import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Room } from '@/lib/schema-generated.zod'
import { RoomsTab } from '../components/RoomsTab'

const { mockToast, mockAdmin } = vi.hoisted(() => ({
  mockToast: { showError: vi.fn(), showWarning: vi.fn(), showInfo: vi.fn() },
  mockAdmin: {
    listRooms: vi.fn(),
    getRoom: vi.fn(),
    forceEndSession: vi.fn(),
  },
}))

vi.mock('@/ui/Toast', () => ({ useToast: () => mockToast }))
vi.mock('@/features/admin/api', () => ({ admin: mockAdmin }))

const ROOMS: Room[] = [
  {
    id: 'room1',
    code: 'ABC123',
    game_id: 'tictactoe',
    owner_id: 'p1',
    status: 'waiting',
    max_players: 2,
    created_at: '2025-01-01T00:00:00Z',
    updated_at: '2025-01-01T00:00:00Z',
  },
  {
    id: 'room2',
    code: 'XYZ789',
    game_id: 'rootaccess',
    owner_id: 'p2',
    status: 'in_progress',
    max_players: 4,
    created_at: '2025-01-02T00:00:00Z',
    updated_at: '2025-01-02T00:00:00Z',
  },
]

describe('RoomsTab', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockAdmin.listRooms.mockResolvedValue({
      items: ROOMS.map(room => ({ room, players: [], settings: {} })),
      total: ROOMS.length,
    })
    mockAdmin.forceEndSession.mockResolvedValue(undefined)
  })

  it('renders rooms table', async () => {
    render(<RoomsTab callerRole='manager' />)
    await waitFor(() => expect(screen.getByTestId('rooms-table')).toBeInTheDocument())
    expect(screen.getByText('ABC123')).toBeInTheDocument()
    expect(screen.getByText('XYZ789')).toBeInTheDocument()
  })

  it('shows empty state when no rooms', async () => {
    mockAdmin.listRooms.mockResolvedValue({ items: [], total: 0 })
    render(<RoomsTab callerRole='manager' />)
    await waitFor(() => expect(screen.getByTestId('rooms-empty')).toBeInTheDocument())
  })

  it('filters rooms by status', async () => {
    render(<RoomsTab callerRole='manager' />)
    await waitFor(() => expect(screen.getByTestId('rooms-table')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('rooms-filter-waiting'))
    expect(screen.getByText('ABC123')).toBeInTheDocument()
    expect(screen.queryByText('XYZ789')).not.toBeInTheDocument()
  })

  it('opens room detail on row click', async () => {
    mockAdmin.getRoom.mockResolvedValue({
      room: ROOMS[0],
      players: [
        {
          id: 'p1',
          username: 'alice',
          role: 'player',
          is_bot: false,
          seat: 0,
          joined_at: '2025-01-01T00:00:00Z',
          created_at: '2025-01-01T00:00:00Z',
        },
      ],
      settings: {},
    })
    render(<RoomsTab callerRole='manager' />)
    await waitFor(() => expect(screen.getByTestId('room-row-room1')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('room-row-room1'))
    await waitFor(() => expect(screen.getByTestId('room-detail')).toBeInTheDocument())
    expect(screen.getByText('alice')).toBeInTheDocument()
  })

  it('shows force-end button for in_progress rooms when manager', async () => {
    mockAdmin.getRoom.mockResolvedValue({
      room: ROOMS[1],
      players: [],
      settings: {},
      active_session_id: 'session2',
    })
    render(<RoomsTab callerRole='manager' />)
    await waitFor(() => expect(screen.getByTestId('room-row-room2')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('room-row-room2'))
    await waitFor(() => expect(screen.getByTestId('force-end-btn')).toBeInTheDocument())
  })

  it('requires a reason before force-ending', async () => {
    mockAdmin.getRoom.mockResolvedValue({
      room: ROOMS[1],
      players: [],
      settings: {},
      active_session_id: 'session2',
    })
    render(<RoomsTab callerRole='manager' />)
    await waitFor(() => expect(screen.getByTestId('room-row-room2')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('room-row-room2'))
    await waitFor(() => expect(screen.getByTestId('force-end-btn')).toBeInTheDocument())
    expect(screen.getByTestId('force-end-btn')).toBeDisabled()
    fireEvent.change(screen.getByTestId('force-end-reason'), { target: { value: '   ' } })
    expect(screen.getByTestId('force-end-btn')).toBeDisabled()
  })

  it('force-ends the active session with the reason', async () => {
    mockAdmin.forceEndSession.mockResolvedValue(undefined)
    mockAdmin.getRoom.mockResolvedValue({
      room: ROOMS[1],
      players: [],
      settings: {},
      active_session_id: 'session2',
    })
    render(<RoomsTab callerRole='manager' />)
    await waitFor(() => expect(screen.getByTestId('room-row-room2')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('room-row-room2'))
    await waitFor(() => expect(screen.getByTestId('force-end-btn')).toBeInTheDocument())
    fireEvent.change(screen.getByTestId('force-end-reason'), {
      target: { value: ' stuck game ' },
    })
    fireEvent.click(screen.getByTestId('force-end-btn'))
    expect(screen.getByRole('alertdialog', { name: 'Force-end this session?' })).toBeInTheDocument()
    expect(mockAdmin.forceEndSession).not.toHaveBeenCalled()
    fireEvent.click(screen.getByTestId('force-end-dialog-confirm'))
    await waitFor(() =>
      expect(mockAdmin.forceEndSession).toHaveBeenCalledWith('session2', 'stuck game'),
    )
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
    expect(mockToast.showInfo).toHaveBeenCalledWith('Session ended.')
  })

  async function openForceEndDialog() {
    mockAdmin.getRoom.mockResolvedValue({
      room: ROOMS[1],
      players: [],
      settings: {},
      active_session_id: 'session2',
    })
    render(<RoomsTab callerRole='manager' />)
    await waitFor(() => expect(screen.getByTestId('room-row-room2')).toBeInTheDocument())
    fireEvent.click(screen.getByTestId('room-row-room2'))
    await waitFor(() => expect(screen.getByTestId('force-end-btn')).toBeInTheDocument())
    fireEvent.change(screen.getByTestId('force-end-reason'), { target: { value: 'stuck' } })
    fireEvent.click(screen.getByTestId('force-end-btn'))
  }

  it('does not force-end when the confirmation is cancelled', async () => {
    await openForceEndDialog()
    fireEvent.click(screen.getByTestId('force-end-dialog-cancel'))
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    expect(mockAdmin.forceEndSession).not.toHaveBeenCalled()
    expect(screen.getByTestId('room-detail')).toBeInTheDocument()
  })

  it('disables the dialog while the session is ending', async () => {
    let finish: () => void = () => {}
    mockAdmin.forceEndSession.mockReturnValue(
      new Promise<void>(resolve => {
        finish = resolve
      }),
    )
    await openForceEndDialog()
    fireEvent.click(screen.getByTestId('force-end-dialog-confirm'))
    await waitFor(() => expect(screen.getByTestId('force-end-dialog-confirm')).toBeDisabled())
    expect(screen.getByTestId('force-end-dialog-confirm')).toHaveTextContent('Ending...')
    expect(screen.getByTestId('force-end-dialog-cancel')).toBeDisabled()
    finish()
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
  })

  it('closes the dialog and reports a failed force-end', async () => {
    mockAdmin.forceEndSession.mockRejectedValue(new Error('end failed'))
    await openForceEndDialog()
    fireEvent.click(screen.getByTestId('force-end-dialog-confirm'))
    await waitFor(() => expect(mockToast.showError).toHaveBeenCalled())
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    expect(screen.getByTestId('room-detail')).toBeInTheDocument()
  })
})
