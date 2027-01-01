import { act, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from 'vitest'
import { RoundSummary } from '../RoundSummary'

const basePlayers = [
  {
    id: 'p1',
    username: 'Alice',
    tokens: 2,
    tokensToWin: 3,
    isWinner: true,
    earnedBackdoorBonus: false,
  },
  {
    id: 'p2',
    username: 'Bob',
    tokens: 1,
    tokensToWin: 3,
    isWinner: false,
    earnedBackdoorBonus: false,
  },
]

let onDismiss: Mock<() => void>

function renderSummary(props: Partial<Parameters<typeof RoundSummary>[0]> = {}) {
  return render(
    <RoundSummary
      round={3}
      winnerId='p1'
      players={basePlayers}
      localPlayerId='p2'
      onDismiss={onDismiss}
      {...props}
    />,
  )
}

beforeEach(() => {
  vi.useFakeTimers()
  onDismiss = vi.fn()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('RoundSummary', () => {
  it('is a dialog named by the round and its winner', () => {
    renderSummary()
    const dialog = screen.getByRole('dialog', { name: 'Round 3 complete Alice wins the round' })
    expect(dialog).toHaveAttribute('aria-modal', 'true')
  })

  it('says so when the local player wins', () => {
    renderSummary({ localPlayerId: 'p1' })
    expect(screen.getByTestId('ra-round-summary-title')).toHaveTextContent('You win the round')
  })

  it('renders a drawn round', () => {
    renderSummary({ winnerId: null })
    expect(screen.getByTestId('ra-round-summary-title')).toHaveTextContent('Round drawn')
  })

  it('lists every player with tokens, and tags the winner in text', () => {
    renderSummary()
    const rows = within(screen.getByTestId('ra-summary-standings')).getAllByRole('listitem')
    expect(rows).toHaveLength(2)
    expect(rows[0]).toHaveTextContent('Alice')
    expect(rows[0]).toHaveTextContent('Round winner')
    expect(rows[0]).toHaveTextContent('2/3')
    expect(rows[1]).not.toHaveTextContent('Round winner')
    expect(rows[1]).toHaveTextContent('1/3')
  })

  it('shows backdoor bonus when earned', () => {
    renderSummary({ players: [{ ...basePlayers[0], earnedBackdoorBonus: true }, basePlayers[1]] })
    expect(screen.getByText('Backdoor bonus')).toBeInTheDocument()
    expect(screen.getByText(/Alice earned \+1 token/)).toBeInTheDocument()
  })

  it('calls onDismiss when continue button clicked', async () => {
    vi.useRealTimers()
    const user = userEvent.setup()
    renderSummary({ autoDismissMs: 999_999 })
    await user.click(screen.getByTestId('ra-summary-continue'))
    expect(onDismiss).toHaveBeenCalled()
  })

  it('closes on Escape', async () => {
    vi.useRealTimers()
    const user = userEvent.setup()
    renderSummary({ autoDismissMs: 999_999 })
    await user.keyboard('{Escape}')
    expect(onDismiss).toHaveBeenCalled()
  })

  it('auto-dismisses after timeout, even when the parent re-renders', () => {
    const { rerender } = renderSummary({ autoDismissMs: 500 })
    act(() => {
      vi.advanceTimersByTime(300)
    })
    // A new inline callback must not restart the countdown.
    rerender(
      <RoundSummary
        round={3}
        winnerId='p1'
        players={basePlayers}
        localPlayerId='p2'
        autoDismissMs={500}
        onDismiss={() => onDismiss()}
      />,
    )
    act(() => {
      vi.advanceTimersByTime(300)
    })
    expect(onDismiss).toHaveBeenCalled()
  })
})
