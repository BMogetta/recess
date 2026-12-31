import { HotkeyManager } from '@tanstack/react-hotkeys'
import { act, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { RootAccess, type RootAccessState } from '../RootAccess'

vi.mock('@/lib/sfx', () => ({
  sfx: { play: vi.fn() },
}))

vi.mock('@/stores/roomStore', () => ({
  useRoomStore: (selector: (s: unknown) => unknown) => selector({ presenceMap: {} }),
}))

vi.mock('@/features/game/top-bar-slot', () => ({
  useGameTopBarSlot: () => null,
}))

function baseState(localId: string, opponentId: string): RootAccessState {
  return {
    round: 1,
    phase: 'playing',
    players: [localId, opponentId],
    tokens: { [localId]: 0, [opponentId]: 0 },
    eliminated: [],
    protected: [],
    backdoor_played_by: [],
    discard_piles: { [localId]: [], [opponentId]: [] },
    set_aside_visible: [],
    deck: ['ping', 'ping'],
    hands: { [localId]: ['buffer_overflow', 'swap'], [opponentId]: [] },
    round_winner_id: null,
    game_winner_id: null,
  }
}

const LOCAL = 'local-1'
const OPP = 'opp-1'
const PLAYERS = [
  { id: LOCAL, username: 'me' },
  { id: OPP, username: 'them' },
]

function renderGame(state: RootAccessState, onMove = vi.fn(), disabled = false) {
  const utils = render(
    <RootAccess
      state={state}
      currentPlayerId={LOCAL}
      localPlayerId={LOCAL}
      onMove={onMove}
      disabled={disabled}
      isOver={false}
      players={PLAYERS}
    />,
  )
  const rerenderWith = (next: RootAccessState, nextDisabled = disabled, current = LOCAL) =>
    utils.rerender(
      <RootAccess
        state={next}
        currentPlayerId={current}
        localPlayerId={LOCAL}
        onMove={onMove}
        disabled={nextDisabled}
        isOver={false}
        players={PLAYERS}
      />,
    )
  return { ...utils, onMove, rerenderWith }
}

function handCard(label: string): HTMLElement {
  const hand = screen.getByRole('group', { name: 'Your hand' })
  const match = within(hand)
    .getAllByTestId('card')
    .find(el => el.textContent?.includes(label))
  if (!match) throw new Error(`hand card ${label} not found`)
  return match
}

function discard() {
  return screen.getByTestId('central-discard')
}

describe('RootAccess optimistic play', () => {
  it('sends the move at once and shows the card on the discard pile', async () => {
    const user = userEvent.setup()
    const { onMove } = renderGame(baseState(LOCAL, OPP))

    await user.click(handCard('BUFFER_OVERFLOW'))
    await user.click(screen.getByRole('button', { name: 'them' }))
    await user.click(screen.getByRole('button', { name: /play/i }))

    expect(onMove).toHaveBeenCalledWith({ card: 'buffer_overflow', target_player_id: OPP })
    expect(within(discard()).getByText('BUFFER_OVERFLOW')).toBeInTheDocument()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('keeps the same card identity when the server confirms the play', async () => {
    const user = userEvent.setup()
    const state = baseState(LOCAL, OPP)
    const { rerenderWith } = renderGame(state)
    await user.click(handCard('BUFFER_OVERFLOW'))
    await user.click(screen.getByRole('button', { name: 'them' }))
    await user.click(screen.getByRole('button', { name: /play/i }))

    const optimistic = within(discard()).getByText('BUFFER_OVERFLOW').closest('[data-enter]')
    expect(optimistic).toHaveAttribute('data-enter', 'move')

    rerenderWith(
      {
        ...state,
        hands: { [LOCAL]: ['swap'], [OPP]: [] },
        discard_piles: { [LOCAL]: ['buffer_overflow'], [OPP]: [] },
        discard_order: [{ player_id: LOCAL, card: 'buffer_overflow' }],
      },
      true,
      OPP,
    )
    // Same DOM node: the server state reused the optimistic card's id.
    expect(within(discard()).getByText('BUFFER_OVERFLOW').closest('[data-enter]')).toBe(optimistic)
  })

  it('flies the card back as soon as the move is rejected', async () => {
    const user = userEvent.setup()
    const onMove = vi.fn(() => Promise.resolve(false))
    renderGame(baseState(LOCAL, OPP), onMove)
    await user.click(handCard('BUFFER_OVERFLOW'))
    await user.click(screen.getByRole('button', { name: 'them' }))
    await user.click(screen.getByRole('button', { name: /play/i }))
    await vi.waitFor(() =>
      expect(within(discard()).queryByText('BUFFER_OVERFLOW')).not.toBeInTheDocument(),
    )
    expect(handCard('BUFFER_OVERFLOW')).toBeInTheDocument()
  })

  it('keeps the card on the pile after an accepted move until the state arrives', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
    const onMove = vi.fn(() => Promise.resolve(true))
    renderGame(baseState(LOCAL, OPP), onMove)
    await user.click(handCard('BUFFER_OVERFLOW'))
    await user.click(screen.getByRole('button', { name: 'them' }))
    await user.click(screen.getByRole('button', { name: /play/i }))
    await act(async () => {
      vi.advanceTimersByTime(3000)
    })
    expect(within(discard()).getByText('BUFFER_OVERFLOW')).toBeInTheDocument()
    vi.useRealTimers()
  })

  it('returns the card to the hand when no outcome ever arrives', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
    const state = baseState(LOCAL, OPP)
    const { rerenderWith } = renderGame(state)
    await user.click(handCard('BUFFER_OVERFLOW'))
    await user.click(screen.getByRole('button', { name: 'them' }))
    await user.click(screen.getByRole('button', { name: /play/i }))

    // onMove returns nothing (lost response): only the fallback applies.
    rerenderWith(state, true)
    rerenderWith(state, false)
    // Still waiting: a slow confirmation must not bounce the card back.
    await act(async () => {
      vi.advanceTimersByTime(2000)
    })
    expect(within(discard()).getByText('BUFFER_OVERFLOW')).toBeInTheDocument()
    await act(async () => {
      vi.advanceTimersByTime(3500)
    })
    await vi.waitFor(() =>
      expect(within(discard()).queryByText('BUFFER_OVERFLOW')).not.toBeInTheDocument(),
    )
    expect(handCard('BUFFER_OVERFLOW')).toBeInTheDocument()
    vi.useRealTimers()
  })

  it('never self-targets Reboot from a quick play; it opens the picker instead', async () => {
    const user = userEvent.setup()
    const state = { ...baseState(LOCAL, OPP), hands: { [LOCAL]: ['reboot', 'ping'], [OPP]: [] } }
    const { onMove } = renderGame(state)
    await user.click(handCard('REBOOT'))
    await user.click(handCard('REBOOT'))
    expect(onMove).not.toHaveBeenCalled()
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })

  it('plays a no-target card straight from a second activation', async () => {
    const user = userEvent.setup()
    const state = { ...baseState(LOCAL, OPP), hands: { [LOCAL]: ['firewall', 'swap'], [OPP]: [] } }
    const { onMove } = renderGame(state)
    await user.click(handCard('FIREWALL'))
    await user.click(handCard('FIREWALL'))
    expect(onMove).toHaveBeenCalledWith({ card: 'firewall' })
  })

  // A targeted card must name an opponent while one can be targeted.
  it('requires a target for Swap while an opponent can be targeted', async () => {
    const user = userEvent.setup()
    const { onMove } = renderGame(baseState(LOCAL, OPP))
    await user.click(handCard('SWAP'))
    await user.click(handCard('SWAP'))
    expect(onMove).not.toHaveBeenCalled()
    expect(screen.getByRole('button', { name: /play/i })).toBeDisabled()
  })

  it('plays Swap with no target when every opponent is protected', async () => {
    const user = userEvent.setup()
    const { onMove } = renderGame({ ...baseState(LOCAL, OPP), protected: [OPP] })
    await user.click(handCard('SWAP'))
    await user.click(handCard('SWAP'))
    expect(onMove).toHaveBeenCalledWith({ card: 'swap' })
  })

  it('uses deck_count for the draw pile when the deck contents are hidden', () => {
    renderGame({ ...baseState(LOCAL, OPP), deck: ['', '', ''], deck_count: 3 })
    expect(screen.getByTestId('card-pile')).toHaveAttribute('title', 'Deck, 3 cards left')
  })
})

describe('RootAccess spectator view', () => {
  it('shows a spectator label instead of a player strip for the viewer id', () => {
    render(
      <RootAccess
        state={baseState(LOCAL, OPP)}
        currentPlayerId={LOCAL}
        localPlayerId='watcher-9'
        onMove={vi.fn()}
        disabled={true}
        isOver={false}
        players={PLAYERS}
      />,
    )
    expect(screen.getByTestId('spectator-strip')).toHaveTextContent('Spectating')
    expect(screen.queryByText('watcher-9'.slice(0, 8))).not.toBeInTheDocument()
    expect(screen.queryByText('you')).not.toBeInTheDocument()
  })
})

describe('RootAccess opponent hand size', () => {
  function opponentCards() {
    return within(screen.getByTestId('opponent-hand')).getAllByTestId('card')
  }

  it('uses hand_counts from the server when present', () => {
    renderGame({ ...baseState(LOCAL, OPP), hand_counts: { [LOCAL]: 2, [OPP]: 3 } })
    expect(opponentCards()).toHaveLength(3)
  })

  it('falls back to one card between turns when hand_counts is absent', () => {
    renderGame(baseState(LOCAL, OPP))
    expect(opponentCards()).toHaveLength(1)
  })
})

describe('RootAccess keyboard shortcuts', () => {
  afterEach(() => HotkeyManager.resetInstance())

  it('picks a card by number, then plays it with Enter once a target is chosen', async () => {
    const user = userEvent.setup()
    const { onMove } = renderGame(baseState(LOCAL, OPP))
    await user.keyboard('1')
    expect(screen.getByRole('dialog')).toBeInTheDocument()
    await user.keyboard('{Enter}')
    expect(onMove).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'them' }))
    act(() => (document.activeElement as HTMLElement | null)?.blur())
    await user.keyboard('{Enter}')
    expect(onMove).toHaveBeenCalledWith({ card: 'buffer_overflow', target_player_id: OPP })
  })
})
