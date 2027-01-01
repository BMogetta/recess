import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { RoomHeader } from '../RoomHeader'

vi.mock('@/ui/Toast', () => ({
  useToast: () => ({ showInfo: vi.fn(), showError: vi.fn() }),
}))

const props = {
  gameName: 'Root Access',
  playerRange: '2-4 players',
  code: 'KX7P2Q',
  isPrivate: false,
  isCooperative: false,
  isSpectator: false,
}

describe('RoomHeader', () => {
  it('shows the game, the code alone in its element, and the room state', () => {
    render(<RoomHeader {...props} />)
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Root Access')
    // e2e reads this element's text as the join code.
    expect(screen.getByTestId('room-code').textContent).toBe('KX7P2Q')
    expect(screen.getByTestId('room-visibility')).toHaveTextContent('Public')
    expect(screen.queryByText('Spectating')).toBeNull()
  })

  it('marks private, co-op and spectating rooms', () => {
    render(<RoomHeader {...props} isPrivate={true} isCooperative={true} isSpectator={true} />)
    expect(screen.getByTestId('room-visibility')).toHaveTextContent('Private')
    expect(screen.getByText('Co-op')).toBeInTheDocument()
    expect(screen.getByText('Spectating')).toBeInTheDocument()
  })

  it('shows no room code for a solo room, and marks it solo', () => {
    render(<RoomHeader {...props} playerRange='1 player' isPrivate={true} isSolo={true} />)
    expect(screen.queryByTestId('room-code')).toBeNull()
    expect(screen.queryByTestId('room-code-copy')).toBeNull()
    expect(screen.getByTestId('room-solo-badge')).toHaveTextContent('Solo')
    expect(screen.getByText('1 player')).toBeInTheDocument()
  })

  it('shows no code block when the server sends no code (private room, not a member)', () => {
    render(<RoomHeader {...props} code='' isPrivate={true} isSpectator={true} />)
    expect(screen.queryByTestId('room-code')).toBeNull()
    expect(screen.queryByTestId('room-code-copy')).toBeNull()
    expect(screen.getByTestId('room-visibility')).toHaveTextContent('Private')
  })

  it('copies the code and confirms it', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.assign(navigator, { clipboard: { writeText } })
    render(<RoomHeader {...props} />)
    fireEvent.click(screen.getByTestId('room-code-copy'))
    expect(writeText).toHaveBeenCalledWith('KX7P2Q')
    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Copied'))
  })
})
