import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { ReplayView } from '@/features/game/Replay'
import { REPLAY_PLAYERS, rootAccessReplayMoves, ticTacToeReplayMoves } from '../replayFixtures'

vi.mock('@/lib/sfx/engine', () => ({
  sfx: { play: vi.fn(), preload: vi.fn() },
}))

describe('replay with the real renderers', () => {
  it('steps a Root Access replay as a spectator: cards move between zones, no hand', async () => {
    const user = userEvent.setup()
    render(
      <ReplayView moves={rootAccessReplayMoves()} gameId='rootaccess' players={REPLAY_PLAYERS} />,
    )
    const next = screen.getByTestId('replay-next-btn')
    await user.click(next)
    const discard = () => screen.getByTestId('central-discard')
    expect(within(discard()).getByText('FIREWALL')).toBeInTheDocument()

    await user.click(next)
    // Sentinel's play comes out of sentinel's face-down hand.
    const sniffer = within(discard()).getByText('SNIFFER').closest('[data-enter]')
    expect(sniffer).toHaveAttribute('data-enter', 'anchor')

    expect(screen.queryByRole('group', { name: 'Your hand' })).not.toBeInTheDocument()
    expect(screen.getByTestId('spectator-strip')).toBeInTheDocument()
  })

  it('steps a TicTacToe replay with the board disabled', async () => {
    const user = userEvent.setup()
    render(
      <ReplayView moves={ticTacToeReplayMoves()} gameId='tictactoe' players={REPLAY_PLAYERS} />,
    )
    await user.click(screen.getByTestId('replay-last-btn'))
    expect(screen.getByRole('button', { name: 'Cell 4: X' })).toBeDisabled()
    expect(document.querySelectorAll('[data-win]')).toHaveLength(3)
  })
})
