import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { SeatReaction, SeatReactionsProvider, type ShownReaction } from '@/ui/reactions'

function seat(shown: ReadonlyMap<string, ShownReaction> | null, playerId = 'alice') {
  const avatar = <span data-testid='avatar' />
  return render(
    shown ? (
      <SeatReactionsProvider value={shown}>
        <SeatReaction playerId={playerId}>{avatar}</SeatReaction>
      </SeatReactionsProvider>
    ) : (
      <SeatReaction playerId={playerId}>{avatar}</SeatReaction>
    ),
  )
}

describe('SeatReaction', () => {
  it('renders only the avatar without a provider', () => {
    const { container } = seat(null)
    expect(container.innerHTML).toBe('<span data-testid="avatar"></span>')
  })

  it('shows the player reaction beside the avatar, hidden from assistive tech', () => {
    seat(new Map([['alice', { id: 'r1', kind: 'good_game' }]]))
    const bubble = screen.getByTestId('seat-reaction-alice')
    expect(bubble).toHaveTextContent('🤝')
    expect(bubble).toHaveTextContent('Good game')
    expect(bubble).toHaveAttribute('aria-hidden', 'true')
    expect(screen.getByTestId('avatar')).toBeInTheDocument()
  })

  it('shows nothing for a player without a reaction', () => {
    seat(new Map([['bob', { id: 'r1', kind: 'wow' }]]))
    expect(screen.queryByTestId('seat-reaction-alice')).not.toBeInTheDocument()
  })
})
