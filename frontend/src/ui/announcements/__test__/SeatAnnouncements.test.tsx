import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SeatReaction } from '@/ui/reactions'
import { ANNOUNCE_SHOW_MS, type Announcement } from '../announcementQueue'
import { SeatAnnouncement, SeatAnnouncements } from '../SeatAnnouncements'

function Table({ items }: { items: Announcement[] }) {
  return (
    <SeatAnnouncements items={items}>
      <SeatReaction playerId='p1'>
        <span>avatar</span>
      </SeatReaction>
      <SeatAnnouncement playerId='me' standalone={true} />
    </SeatAnnouncements>
  )
}

const ping: Announcement = {
  key: '1:0',
  playerId: 'p1',
  name: 'sentinel',
  text: 'Ping you: I guess FIREWALL',
}

describe('SeatAnnouncements', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('shows a declaration beside the seat and reads it once, then clears it', () => {
    const { rerender } = render(<Table items={[]} />)
    rerender(<Table items={[ping]} />)
    const bubble = screen.getByTestId('seat-announcement-p1')
    expect(bubble).toHaveTextContent('Ping you: I guess FIREWALL')
    expect(bubble).toHaveAttribute('aria-hidden', 'true')
    const announcer = screen.getByTestId('seat-announcer')
    expect(announcer).toHaveAttribute('aria-live', 'polite')
    expect(announcer).toHaveTextContent('sentinel: Ping you: I guess FIREWALL')

    // The next move no longer carries the guess: the line stays.
    rerender(<Table items={[]} />)
    act(() => vi.advanceTimersByTime(ANNOUNCE_SHOW_MS - 1))
    expect(screen.getByTestId('seat-announcement-p1')).toBeInTheDocument()
    act(() => vi.advanceTimersByTime(1))
    expect(screen.queryByTestId('seat-announcement-p1')).not.toBeInTheDocument()
    expect(announcer).toHaveTextContent('')
  })

  it('shows the local player their own line on a seat without an avatar', () => {
    const { rerender } = render(<Table items={[]} />)
    rerender(<Table items={[{ key: 'b', playerId: 'me', text: 'I bid 3' }]} />)
    expect(screen.getByTestId('seat-announcement-me')).toHaveTextContent('I bid 3')
  })

  it('renders nothing extra without a provider', () => {
    render(
      <SeatReaction playerId='p1'>
        <span>avatar</span>
      </SeatReaction>,
    )
    expect(screen.queryByTestId('seat-announcement-p1')).not.toBeInTheDocument()
  })
})
