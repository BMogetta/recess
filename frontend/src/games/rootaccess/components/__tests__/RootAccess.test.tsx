import { HotkeyManager } from '@tanstack/react-hotkeys'
import { act, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { sfx } from '@/lib/sfx'
import { useSettingsStore } from '@/stores/settingsStore'
import { RootAccess, type RootAccessState, snifferRevealOf } from '../RootAccess'

vi.mock('@/lib/sfx/engine', () => ({
  sfx: { play: vi.fn(), preload: vi.fn() },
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

const LIN = 'lin-1'

/** Three seats, the local player's turn, with the given hands. */
function renderThree(hands: Record<string, string[]>, extra: Partial<RootAccessState> = {}) {
  const onMove = vi.fn()
  const state: RootAccessState = {
    ...baseState(LOCAL, OPP),
    players: [LOCAL, OPP, LIN],
    tokens: { [LOCAL]: 0, [OPP]: 0, [LIN]: 0 },
    discard_piles: { [LOCAL]: [], [OPP]: [], [LIN]: [] },
    hands: { [OPP]: [], [LIN]: [], ...hands },
    ...extra,
  }
  render(
    <RootAccess
      state={state}
      currentPlayerId={LOCAL}
      localPlayerId={LOCAL}
      onMove={onMove}
      disabled={false}
      isOver={false}
      players={[...PLAYERS, { id: LIN, username: 'lin' }]}
    />,
  )
  return { onMove }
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

  // With one opponent left the target is picked already: no seat click.
  it('plays Swap on the only opponent without a target click', async () => {
    const user = userEvent.setup()
    const { onMove } = renderGame(baseState(LOCAL, OPP))
    await user.click(handCard('SWAP'))
    expect(screen.getByRole('button', { name: 'Play swap on them' })).toBeEnabled()
    expect(screen.getByRole('button', { name: 'Swap with them' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    await user.click(handCard('SWAP'))
    expect(onMove).toHaveBeenCalledWith({ card: 'swap', target_player_id: OPP })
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

  it('picks a card by number, then plays it with Enter on the preselected target', async () => {
    const user = userEvent.setup()
    const { onMove } = renderGame(baseState(LOCAL, OPP))
    await user.keyboard('1')
    expect(screen.getByRole('dialog')).toBeInTheDocument()
    act(() => (document.activeElement as HTMLElement | null)?.blur())
    await user.keyboard('{Enter}')
    expect(onMove).toHaveBeenCalledWith({ card: 'buffer_overflow', target_player_id: OPP })
  })

  it('waits for a seat pick before Enter plays with several opponents', async () => {
    const user = userEvent.setup()
    const { onMove } = renderThree({ [LOCAL]: ['buffer_overflow', 'swap'] })
    await user.keyboard('1')
    act(() => (document.activeElement as HTMLElement | null)?.blur())
    await user.keyboard('{Enter}')
    expect(onMove).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Compare with lin' }))
    act(() => (document.activeElement as HTMLElement | null)?.blur())
    await user.keyboard('{Enter}')
    expect(onMove).toHaveBeenCalledWith({ card: 'buffer_overflow', target_player_id: LIN })
  })
})

describe('RootAccess sounds', () => {
  const played = () => vi.mocked(sfx.play).mock.calls.map(([id]) => id)

  beforeEach(() => {
    vi.mocked(sfx.play).mockClear()
  })

  it('deals the opening hand, then draws the second card with its animation', () => {
    vi.useFakeTimers()
    renderGame(baseState(LOCAL, OPP))
    expect(played()).toEqual(['card.deal'])
    act(() => {
      vi.advanceTimersByTime(350)
    })
    expect(played()).toEqual(['card.deal', 'card.draw'])
    vi.useRealTimers()
  })

  it('plays the own card as it is sent', async () => {
    const user = userEvent.setup()
    renderGame(
      baseState(LOCAL, OPP),
      vi.fn(() => Promise.resolve(true)),
    )
    vi.mocked(sfx.play).mockClear()
    await user.click(handCard('BUFFER_OVERFLOW'))
    await user.click(screen.getByRole('button', { name: /play/i }))
    expect(played()).toContain('card.play')
  })

  it("sounds an opponent's discard, a token, and the shuffle of a new round", () => {
    const state = baseState(LOCAL, OPP)
    const { rerenderWith } = renderGame(state)
    vi.mocked(sfx.play).mockClear()

    rerenderWith({ ...state, discard_order: [{ player_id: OPP, card: 'ping' }] })
    expect(played()).toEqual(['card.discard'])

    vi.mocked(sfx.play).mockClear()
    rerenderWith({ ...state, round: 2, tokens: { [LOCAL]: 1, [OPP]: 0 } })
    // The round end slot has no file yet: only the shuffle and the token sound.
    expect(played().sort()).toEqual(['card.shuffle', 'chip.place'])
  })

  it('pulls the Debugger cards for the local player only', () => {
    const state = baseState(LOCAL, OPP)
    const debugging: RootAccessState = {
      ...state,
      phase: 'debugger_pending',
      debugger_choices: ['ping', 'swap', 'reboot'],
    }
    const { rerenderWith } = renderGame(state)
    vi.mocked(sfx.play).mockClear()
    rerenderWith(debugging, false, OPP)
    expect(played()).toEqual([])
    rerenderWith(state)
    rerenderWith(debugging)
    expect(played()).toEqual(['card.pack_pull'])
  })

  it('stays quiet about a Debugger already up on a reload', () => {
    renderGame({
      ...baseState(LOCAL, OPP),
      phase: 'debugger_pending',
      debugger_choices: ['ping', 'swap', 'reboot'],
    })
    expect(played()).not.toContain('card.pack_pull')
  })

  it("sounds an opponent's discard that starts a new round's pile", () => {
    const state = baseState(LOCAL, OPP)
    const { rerenderWith } = renderGame({
      ...state,
      discard_order: [
        { player_id: LOCAL, card: 'ping' },
        { player_id: OPP, card: 'swap' },
      ],
    })
    vi.mocked(sfx.play).mockClear()
    rerenderWith({ ...state, round: 2, discard_order: [{ player_id: OPP, card: 'ping' }] })
    expect(played()).toContain('card.discard')
  })
})

describe('RootAccess - Sniffer reveal', () => {
  function sniffed(): RootAccessState {
    const state = baseState(LOCAL, OPP)
    return {
      ...state,
      hands: { [LOCAL]: ['ping'], [OPP]: [] },
      discard_piles: { [LOCAL]: ['sniffer'], [OPP]: [] },
      discard_order: [{ player_id: LOCAL, card: 'sniffer' }],
      private_reveals: { [LOCAL]: 'swap' },
      last_play: { round: 1, index: 0, player_id: LOCAL, card: 'sniffer', target_player_id: OPP },
    }
  }

  it('keeps the reveal on screen after the next move drops it', async () => {
    const user = userEvent.setup()
    const state = sniffed()
    const { rerenderWith } = renderGame(state)
    const dialog = screen.getByRole('dialog', { name: "You sniffed them's card" })
    expect(dialog).toHaveAccessibleDescription('SWAP')

    // The bot plays at once: the state no longer carries the reveal.
    const { private_reveals: _, ...after } = state
    rerenderWith(
      {
        ...after,
        discard_order: [...(state.discard_order ?? []), { player_id: OPP, card: 'firewall' }],
        last_play: { round: 1, index: 1, player_id: OPP, card: 'firewall' },
      },
      true,
      OPP,
    )
    expect(screen.getByRole('dialog', { name: "You sniffed them's card" })).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Got it' }))
    expect(screen.queryByTestId('reveal-dialog')).not.toBeInTheDocument()
    // Seeing the same reveal again does not reopen it.
    rerenderWith(state)
    expect(screen.queryByTestId('reveal-dialog')).not.toBeInTheDocument()
  })

  it('shows no reveal to a spectator', () => {
    render(
      <RootAccess
        state={sniffed()}
        currentPlayerId={OPP}
        localPlayerId='watcher'
        onMove={vi.fn()}
        disabled={true}
        isOver={false}
        players={PLAYERS}
      />,
    )
    expect(screen.queryByTestId('reveal-dialog')).not.toBeInTheDocument()
  })
})

describe('snifferRevealOf', () => {
  it('falls back to the pile size when the server sends no last_play', () => {
    const state: RootAccessState = {
      ...baseState(LOCAL, OPP),
      discard_piles: { [LOCAL]: ['sniffer'], [OPP]: [] },
      private_reveals: { [LOCAL]: 'root' },
    }
    expect(snifferRevealOf(state, LOCAL)).toEqual({ key: '1:1', card: 'root', targetId: null })
    expect(snifferRevealOf(state, OPP)).toBeNull()
  })
})

describe('RootAccess - Ping guess announcement', () => {
  it("says the bot's guess beside its seat and keeps it after the next move", () => {
    const state = baseState(LOCAL, OPP)
    const { rerenderWith } = renderGame(state)
    const pinged: RootAccessState = {
      ...state,
      discard_order: [{ player_id: OPP, card: 'ping' }],
      last_play: {
        round: 1,
        index: 0,
        player_id: OPP,
        card: 'ping',
        target_player_id: LOCAL,
        guess: 'firewall',
      },
    }
    rerenderWith(pinged)
    expect(screen.getByTestId(`seat-announcement-${OPP}`)).toHaveTextContent(
      'Ping you: I guess FIREWALL',
    )
    expect(screen.getByTestId('seat-announcer')).toHaveTextContent(
      'them: Ping you: I guess FIREWALL',
    )
    rerenderWith({
      ...pinged,
      last_play: { round: 1, index: 1, player_id: LOCAL, card: 'backdoor' },
    })
    expect(screen.getByTestId(`seat-announcement-${OPP}`)).toBeInTheDocument()
  })

  it("says the local player's own guess beside their own seat", () => {
    const state = baseState(LOCAL, OPP)
    const { rerenderWith } = renderGame(state)
    rerenderWith({
      ...state,
      last_play: {
        round: 1,
        index: 0,
        player_id: LOCAL,
        card: 'ping',
        target_player_id: OPP,
        guess: 'swap',
      },
    })
    expect(screen.getByTestId(`seat-announcement-${LOCAL}`)).toHaveTextContent(
      'Ping them: I guess SWAP',
    )
  })
})

describe('RootAccess - picking a target at the table', () => {
  it('offers the open seats and says why a seat cannot be picked', async () => {
    const user = userEvent.setup()
    const { onMove } = renderThree({ [LOCAL]: ['sniffer', 'swap'] }, { protected: [OPP] })
    await user.click(handCard('SNIFFER'))
    expect(screen.getByRole('button', { name: 'them: protected by a Firewall' })).toBeDisabled()
    // Lin is the only open seat: picked already.
    const lin = screen.getByRole('button', { name: 'Sniff lin' })
    expect(lin).toHaveAttribute('aria-pressed', 'true')
    await user.click(screen.getByRole('button', { name: 'Play sniffer on lin' }))
    expect(onMove).toHaveBeenCalledWith({ card: 'sniffer', target_player_id: LIN })
  })

  it('asks for a seat when several can be picked', async () => {
    const user = userEvent.setup()
    renderThree({ [LOCAL]: ['sniffer', 'swap'] })
    await user.click(handCard('SNIFFER'))
    expect(screen.getByText('Pick a player at the table')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Play sniffer' })).toBeDisabled()
    await user.click(screen.getByRole('button', { name: 'Sniff them' }))
    expect(screen.getByRole('button', { name: 'Play sniffer on them' })).toBeEnabled()
    // Activating the picked seat again clears the pick.
    await user.click(screen.getByRole('button', { name: 'Sniff them' }))
    expect(screen.getByRole('button', { name: 'Play sniffer' })).toBeDisabled()
  })

  it('opens the Ping guess beside the picked seat', async () => {
    const user = userEvent.setup()
    const { onMove } = renderThree({ [LOCAL]: ['ping', 'swap'] })
    await user.click(handCard('PING'))
    await user.click(screen.getByRole('button', { name: 'Ping lin' }))
    const guess = screen.getByRole('dialog', { name: "Guess lin's card" })
    await user.click(within(guess).getByRole('button', { name: /FIREWALL/ }))
    expect(screen.queryByRole('dialog', { name: "Guess lin's card" })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Ping lin: FIREWALL' }))
    expect(onMove).toHaveBeenCalledWith({
      card: 'ping',
      target_player_id: LIN,
      guess: 'firewall',
    })
  })

  it('opens the Ping guess at once against the only opponent', async () => {
    const user = userEvent.setup()
    renderGame({ ...baseState(LOCAL, OPP), hands: { [LOCAL]: ['ping', 'swap'], [OPP]: [] } })
    await user.click(handCard('PING'))
    expect(screen.getByRole('dialog', { name: "Guess them's card" })).toBeInTheDocument()
  })

  it('lets Reboot pick the own seat, so one opponent still needs a pick', async () => {
    const user = userEvent.setup()
    const { onMove } = renderGame({
      ...baseState(LOCAL, OPP),
      hands: { [LOCAL]: ['reboot', 'ping'], [OPP]: [] },
    })
    await user.click(handCard('REBOOT'))
    expect(screen.getByRole('button', { name: 'Reboot them' })).toHaveAttribute(
      'aria-pressed',
      'false',
    )
    await user.click(screen.getByRole('button', { name: 'Reboot yourself' }))
    await user.click(screen.getByRole('button', { name: 'Play reboot on you' }))
    expect(onMove).toHaveBeenCalledWith({ card: 'reboot', target_player_id: LOCAL })
  })
})

describe('RootAccess - play without confirmation', () => {
  function setPlayWithoutConfirmation(on: boolean) {
    useSettingsStore.setState({
      settings: {
        ...DEFAULT_SETTINGS,
        game_settings: { rootaccess: { play_without_confirmation: on } },
      },
    })
  }
  afterEach(() => {
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } })
    HotkeyManager.resetInstance()
  })

  it('keeps the confirm step by default', async () => {
    const user = userEvent.setup()
    const state = { ...baseState(LOCAL, OPP), hands: { [LOCAL]: ['firewall', 'swap'], [OPP]: [] } }
    const { onMove } = renderGame(state)
    await user.click(handCard('FIREWALL'))
    expect(onMove).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: /play firewall/i }))
    expect(onMove).toHaveBeenCalledWith({ card: 'firewall' })
  })

  it('keeps the confirm step when the setting is explicitly off', async () => {
    setPlayWithoutConfirmation(false)
    const user = userEvent.setup()
    const { onMove } = renderGame(baseState(LOCAL, OPP))
    await user.click(handCard('SWAP'))
    expect(onMove).not.toHaveBeenCalled()
    expect(screen.getByRole('button', { name: 'Play swap on them' })).toBeEnabled()
  })

  it('plays a card that needs no target on the first click', async () => {
    setPlayWithoutConfirmation(true)
    const user = userEvent.setup()
    const state = { ...baseState(LOCAL, OPP), hands: { [LOCAL]: ['firewall', 'swap'], [OPP]: [] } }
    const { onMove } = renderGame(state)
    await user.click(handCard('FIREWALL'))
    expect(onMove).toHaveBeenCalledWith({ card: 'firewall' })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('plays on the only opponent on the first click', async () => {
    setPlayWithoutConfirmation(true)
    const user = userEvent.setup()
    const { onMove } = renderGame(baseState(LOCAL, OPP))
    await user.click(handCard('SWAP'))
    expect(onMove).toHaveBeenCalledWith({ card: 'swap', target_player_id: OPP })
  })

  it('sends the play as soon as a seat is picked', async () => {
    setPlayWithoutConfirmation(true)
    const user = userEvent.setup()
    const { onMove } = renderThree({ [LOCAL]: ['sniffer', 'swap'] })
    await user.click(handCard('SNIFFER'))
    expect(onMove).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Sniff lin' }))
    expect(onMove).toHaveBeenCalledWith({ card: 'sniffer', target_player_id: LIN })
    expect(onMove).toHaveBeenCalledTimes(1)
  })

  it('lets Reboot send on the own seat pick', async () => {
    setPlayWithoutConfirmation(true)
    const user = userEvent.setup()
    const { onMove } = renderGame({
      ...baseState(LOCAL, OPP),
      hands: { [LOCAL]: ['reboot', 'ping'], [OPP]: [] },
    })
    await user.click(handCard('REBOOT'))
    expect(onMove).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Reboot yourself' }))
    expect(onMove).toHaveBeenCalledWith({ card: 'reboot', target_player_id: LOCAL })
  })

  it('sends a Ping as soon as the guess is chosen, with several opponents', async () => {
    setPlayWithoutConfirmation(true)
    const user = userEvent.setup()
    const { onMove } = renderThree({ [LOCAL]: ['ping', 'swap'] })
    await user.click(handCard('PING'))
    await user.click(screen.getByRole('button', { name: 'Ping lin' }))
    expect(onMove).not.toHaveBeenCalled()
    const guess = screen.getByRole('dialog', { name: "Guess lin's card" })
    await user.click(within(guess).getByRole('button', { name: /FIREWALL/ }))
    expect(onMove).toHaveBeenCalledWith({ card: 'ping', target_player_id: LIN, guess: 'firewall' })
  })

  it('sends a Ping against the only opponent once the guess is chosen', async () => {
    setPlayWithoutConfirmation(true)
    const user = userEvent.setup()
    const { onMove } = renderGame({
      ...baseState(LOCAL, OPP),
      hands: { [LOCAL]: ['ping', 'swap'], [OPP]: [] },
    })
    await user.click(handCard('PING'))
    expect(onMove).not.toHaveBeenCalled()
    const guess = screen.getByRole('dialog', { name: "Guess them's card" })
    await user.click(within(guess).getByRole('button', { name: /FIREWALL/ }))
    expect(onMove).toHaveBeenCalledWith({ card: 'ping', target_player_id: OPP, guess: 'firewall' })
  })

  it('plays from the keyboard: the card number sends it', async () => {
    setPlayWithoutConfirmation(true)
    const user = userEvent.setup()
    const { onMove } = renderGame(baseState(LOCAL, OPP))
    await user.keyboard('1')
    expect(onMove).toHaveBeenCalledWith({ card: 'buffer_overflow', target_player_id: OPP })
  })

  it('sends a Ping with no valid target at once, as it needs no guess', async () => {
    setPlayWithoutConfirmation(true)
    const user = userEvent.setup()
    const { onMove } = renderGame({
      ...baseState(LOCAL, OPP),
      protected: [OPP],
      hands: { [LOCAL]: ['ping', 'swap'], [OPP]: [] },
    })
    await user.click(handCard('PING'))
    expect(onMove).toHaveBeenCalledWith({ card: 'ping' })
  })
})
