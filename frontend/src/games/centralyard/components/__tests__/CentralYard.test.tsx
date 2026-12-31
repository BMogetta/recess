import { HotkeyManager } from '@tanstack/react-hotkeys'
import { act, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { centralYardFixture } from '@/features/devtools/games-preview/centralYardFixtures'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import { CentralYard } from '../CentralYard'
import type { CentralYardState } from '../types'

vi.mock('@/features/game/top-bar-slot', () => ({
  useGameTopBarSlot: () => null,
}))

type Scenario = Parameters<typeof centralYardFixture>[0]

function renderScenario(scenario: Scenario, onMove = vi.fn(() => Promise.resolve(true))) {
  const f = centralYardFixture(scenario)
  const utils = render(
    <CentralYard
      state={f.state}
      currentPlayerId={f.currentPlayerId}
      localPlayerId={f.localPlayerId}
      onMove={onMove}
      disabled={f.disabled}
      isOver={f.isOver}
      players={f.players}
    />,
  )
  return { ...utils, onMove, fixture: f }
}

function market() {
  return within(screen.getByTestId('cy-market'))
}

function hand() {
  return within(screen.getByTestId('card-hand'))
}

describe('CentralYard', () => {
  // Move hints default to on; most cases cover the plain table.
  beforeEach(() =>
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, show_move_hints: false } }),
  )
  afterEach(() => useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } }))

  it('marks the hand cards that can be sold now when move hints are on', () => {
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, show_move_hints: true } })
    renderScenario('sellBonus')
    const hinted = [...screen.getByTestId('card-hand').querySelectorAll('[data-hint]')]
    expect(hinted.length).toBeGreaterThan(0)
    for (const pose of hinted) {
      expect(pose.querySelector('button')).toHaveAccessibleName(
        expect.stringContaining('Can be sold now'),
      )
    }
  })

  it('marks no hand card with move hints off', () => {
    renderScenario('sellBonus')
    expect(screen.getByTestId('card-hand').querySelector('[data-hint]')).toBeNull()
  })

  it('offers its own hand sorts and remembers the pick for Central Yard', async () => {
    const user = userEvent.setup()
    renderScenario('sellBonus')
    await user.click(screen.getByTestId('hand-sort-trigger'))
    const names = screen.getAllByRole('menuitem').map(i => i.textContent?.replace('✓', '').trim())
    expect(names).toEqual(['As drawn (current)', 'By goods', 'By value', 'Your order'])
    await user.click(screen.getByRole('menuitem', { name: 'By goods' }))
    expect(useSettingsStore.getState().settings.hand_sort).toEqual({ centralyard: 'type' })
    expect(screen.getByTestId('hand-sort-trigger')).toHaveAccessibleName('Sort hand: By goods')
  })

  it('shows the opponent hand as a count and hides bonus values', () => {
    renderScenario('sellBonus')
    expect(screen.getByRole('group', { name: "warden's hand, 2 cards" })).toBeInTheDocument()
    const earned = screen.getByTestId('cy-earned-p-bot')
    expect(
      within(earned).getByRole('img', { name: /4-card bonus token, value \?/ }),
    ).toBeInTheDocument()
    expect(screen.getByLabelText('4-card bonus pile, 5 face-down tokens')).toBeInTheDocument()
  })

  it('names the seals and the earned tokens of a seat once each', () => {
    renderScenario('mid')
    expect(screen.getByTestId('cy-seals-p-local')).toHaveAccessibleName('Respect Seals: 1 of 2')
    expect(
      screen.getByTestId('cy-seals-p-local').querySelectorAll('[data-kind="seal-won"]'),
    ).toHaveLength(1)
    const earned = within(screen.getByTestId('cy-earned-p-local')).getByRole('img')
    expect(earned.getAttribute('aria-label')).toMatch(/^Goods tokens worth 8 points \(/)
    expect(earned.querySelectorAll('[data-kind="good"]')).toHaveLength(2)
  })

  it('shows token stacks with their top values', () => {
    renderScenario('mid')
    expect(screen.getByTestId('cy-stack-tea').getAttribute('aria-label')).toBe(
      'Tea tokens: 5 left, top token worth 3',
    )
    expect(screen.getByTestId('cy-stack-phone').getAttribute('aria-label')).toContain(
      'top token worth 5',
    )
  })

  it('draws the supply piles with their state and one name each', () => {
    renderScenario('stalled')
    const phones = screen.getByTestId('cy-stack-phone')
    expect(phones.getAttribute('aria-label')).toBe('Phones tokens: none left')
    expect(phones.querySelector('[data-kind="stack"]')).toHaveAttribute('data-empty', 'true')
    expect(
      screen.getByTestId('cy-stack-tea').querySelector('[data-kind="stack"]'),
    ).not.toHaveAttribute('data-empty')
    expect(screen.getByTestId('cy-bonus-BON_5')).toHaveAccessibleName(
      '5+ card bonus pile, 0 face-down tokens',
    )
    expect(
      screen.getByTestId('cy-bonus-BON_5').querySelector('[data-kind="bonus-pile"]'),
    ).toHaveAttribute('data-empty', 'true')
    const yard = screen.getByTestId('cy-yard-token')
    expect(yard).toHaveAccessibleName('Yard control token, worth 5 points. Leading: Tied')
    expect(yard.querySelector('[data-state]')).toHaveAttribute('data-state', 'tied')
  })

  it('marks the yard control leader on the token', () => {
    renderScenario('mid')
    const yard = screen.getByTestId('cy-yard-token')
    expect(yard.getAttribute('aria-label')).toMatch(/Leading: (?!Tied)/)
    expect(yard.querySelector('[data-state]')).toHaveAttribute('data-state', 'leading')
  })

  it('takes a market card', async () => {
    const user = userEvent.setup()
    const { onMove } = renderScenario('mid')
    await user.click(market().getAllByRole('button', { name: 'Shivs' })[0])
    const submit = screen.getByTestId('cy-action-submit')
    expect(submit).toHaveTextContent('Take card')
    await user.click(submit)
    expect(onMove).toHaveBeenCalledWith({ action: 'take_good', slot: 2 })
  })

  it('selecting a guard selects every guard and takes them all', async () => {
    const user = userEvent.setup()
    const { onMove } = renderScenario('start')
    const guards = market().getAllByRole('button', { name: 'Bribed Guard' })
    expect(guards).toHaveLength(3)
    await user.click(guards[1])
    expect(market().getAllByRole('button', { name: 'Bribed Guard Selected' })).toHaveLength(3)
    await user.click(screen.getByTestId('cy-action-submit'))
    expect(onMove).toHaveBeenCalledWith({ action: 'take_guards' })
  })

  it('multi-selects hand cards to sell and previews the bonus', async () => {
    const user = userEvent.setup()
    const { onMove } = renderScenario('sellBonus')
    for (const card of hand().getAllByRole('button', { name: 'Clothes' })) {
      await user.click(card)
    }
    expect(screen.getByTestId('cy-hint')).toHaveTextContent(
      'Sell 4 Clothes for 13 points. Plus a 4-card bonus token.',
    )
    await user.click(screen.getByTestId('cy-action-submit'))
    expect(onMove).toHaveBeenCalledWith({ action: 'sell', good: 'GOOD_CLOTHES', count: 4 })
  })

  it('builds an exchange with a hand card and a guard and blocks illegal ones', async () => {
    const user = userEvent.setup()
    const { onMove } = renderScenario('mid')
    const shivs = market().getAllByRole('button', { name: 'Shivs' })
    await user.click(shivs[0])
    await user.click(shivs[1])
    // Giving the shiv in hand for shivs breaks the same-type rule.
    await user.click(hand().getByRole('button', { name: 'Shivs' }))
    await user.click(screen.getByTestId('cy-guard-plus'))
    expect(screen.getByTestId('cy-hint')).toHaveTextContent('cannot give and take the same')
    expect(screen.getByTestId('cy-action-submit')).toBeDisabled()

    await user.click(hand().getByRole('button', { name: 'Shivs Selected' }))
    await user.click(hand().getAllByRole('button', { name: 'Cigarettes' })[0])
    const submit = screen.getByTestId('cy-action-submit')
    expect(submit).toHaveTextContent('Exchange 2')
    await user.click(submit)
    expect(onMove).toHaveBeenCalledWith({
      action: 'exchange',
      take_slots: [2, 3],
      give: ['GOOD_CIGS', 'UTIL_GUARD'],
    })
  })

  it('re-enables input when the server rejects a move', async () => {
    const user = userEvent.setup()
    const onMove = vi.fn(() => Promise.resolve(false))
    renderScenario('mid', onMove)
    await user.click(market().getByRole('button', { name: 'Tea' }))
    await act(async () => {
      await user.click(screen.getByTestId('cy-action-submit'))
    })
    expect(screen.getByTestId('cy-action-submit')).not.toBeDisabled()
  })

  it('does not accept input on the opponent turn', () => {
    const { onMove } = renderScenario('opponentTurn')
    expect(screen.getByTestId('cy-hint')).toHaveTextContent('Waiting for warden')
    expect(screen.getByTestId('cy-action-submit')).toBeDisabled()
    // Market cards are not interactive while it is not our turn.
    expect(market().queryAllByRole('button')).toHaveLength(0)
    expect(onMove).not.toHaveBeenCalled()
  })

  it('says the own move is sending instead of waiting for the player', async () => {
    const user = userEvent.setup()
    // The move never resolves: it stays in flight for the rest of the test.
    const onMove = vi.fn(() => new Promise<boolean>(() => {}))
    const { rerender, fixture: f } = renderScenario('mid', onMove)
    await user.click(market().getAllByRole('button', { name: 'Shivs' })[0])
    await user.click(screen.getByTestId('cy-action-submit'))
    expect(onMove).toHaveBeenCalled()
    // The game page disables the renderer until the move request settles.
    rerender(
      <CentralYard
        state={f.state}
        currentPlayerId={f.currentPlayerId}
        localPlayerId={f.localPlayerId}
        onMove={onMove}
        disabled={true}
        isOver={f.isOver}
        players={f.players}
      />,
    )
    expect(screen.getByTestId('cy-hint')).toHaveTextContent('Sending...')
    expect(screen.getByTestId('cy-hint')).not.toHaveTextContent('Waiting for')
  })

  it('says sending when the page disables the own turn after a state update', () => {
    // A server update can reset the local pending flag while the request is
    // still open: the page keeps the renderer disabled on the own turn.
    const f = centralYardFixture('mid')
    render(
      <CentralYard
        state={f.state}
        currentPlayerId={f.currentPlayerId}
        localPlayerId={f.localPlayerId}
        onMove={vi.fn()}
        disabled={true}
        isOver={false}
        players={f.players}
      />,
    )
    expect(screen.getByTestId('cy-hint')).toHaveTextContent('Sending...')
  })

  it('shows the round summary with the scoring breakdown and dismisses it', async () => {
    const user = userEvent.setup()
    renderScenario('roundEnd')
    // The local player is named "you" in the fixture.
    const dialog = screen.getByRole('dialog', { name: 'Round 1 complete You win the round' })
    expect(dialog).toHaveAccessibleDescription(/goods stacks ran out/)
    expect(within(dialog).getByText('9 (3 + 6)')).toBeInTheDocument()
    expect(within(dialog).getByText('52')).toBeInTheDocument()
    await user.click(screen.getByTestId('cy-summary-continue'))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('leaves the end of the match to the platform summary and shows no action bar', () => {
    renderScenario('gameOver')
    expect(screen.queryByTestId('cy-round-summary')).not.toBeInTheDocument()
    expect(screen.queryByTestId('cy-actions')).not.toBeInTheDocument()
  })

  it('shows a forfeit instead of a stale round summary', () => {
    const f = centralYardFixture('gameOver')
    render(
      <CentralYard
        state={{ ...f.state, forfeit: 'p-bot', winner_id: 'p-local' }}
        currentPlayerId={f.currentPlayerId}
        localPlayerId={f.localPlayerId}
        onMove={vi.fn()}
        disabled={true}
        isOver={true}
        players={f.players}
      />,
    )
    expect(screen.getByTestId('cy-forfeit')).toHaveTextContent(
      'warden ran out of time and forfeited. you wins the match.',
    )
    expect(screen.queryByTestId('cy-round-summary')).not.toBeInTheDocument()
  })

  it('does not reopen the previous round summary once the new round has moves', () => {
    const f = centralYardFixture('roundEnd')
    render(
      <CentralYard
        state={{ ...f.state, round_turns: 2 }}
        currentPlayerId={f.currentPlayerId}
        localPlayerId={f.localPlayerId}
        onMove={vi.fn()}
        disabled={true}
        isOver={false}
        players={f.players}
      />,
    )
    expect(screen.queryByTestId('cy-round-summary')).not.toBeInTheDocument()
  })

  it('gives market and hand cards unique test ids and clears with Escape', async () => {
    const user = userEvent.setup()
    renderScenario('mid')
    expect(screen.getByTestId('cy-market-2')).toHaveTextContent('Shivs')
    expect(screen.getByTestId('cy-hand-0')).toHaveTextContent('Shivs')
    const tea = hand().getAllByRole('button', { name: 'Tea' })[0]
    await user.click(tea)
    expect(hand().getByRole('button', { name: 'Tea Selected' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    await user.keyboard('{Escape}')
    expect(hand().queryByRole('button', { name: 'Tea Selected' })).not.toBeInTheDocument()
  })

  it('announces the last action politely', () => {
    renderScenario('sellBonus')
    const live = screen.getByTestId('cy-announce')
    expect(live).toHaveAttribute('aria-live', 'polite')
    expect(live).toHaveTextContent('warden sold 4 Pills for 22 points.')
  })

  it('renders spectators without a local hand', () => {
    renderScenario('spectator')
    expect(screen.queryByTestId('card-hand')).not.toBeInTheDocument()
    expect(screen.queryByTestId('cy-actions')).not.toBeInTheDocument()
  })

  it('clears the selection when a new state arrives', async () => {
    const user = userEvent.setup()
    const { rerender, fixture } = renderScenario('mid')
    await user.click(market().getByRole('button', { name: 'Tea' }))
    expect(market().getByRole('button', { name: 'Tea Selected' })).toBeInTheDocument()
    const next: CentralYardState = {
      ...fixture.state,
      market: ['UTIL_GUARD', 'GOOD_CLOTHES', 'GOOD_SHIV', 'GOOD_SHIV', 'GOOD_PILLS'],
    }
    rerender(
      <CentralYard
        state={next}
        currentPlayerId={fixture.currentPlayerId}
        localPlayerId={fixture.localPlayerId}
        onMove={vi.fn()}
        disabled={false}
        isOver={false}
        players={fixture.players}
      />,
    )
    // The replaced card may still be animating out; the selection itself is gone.
    expect(market().getByRole('button', { name: 'Pills' })).toBeInTheDocument()
    expect(screen.getByTestId('cy-action-submit')).toHaveTextContent('Choose cards')
  })

  it('warns politely when the no-progress rule is about to end the round', () => {
    renderScenario('stalled')
    const warning = screen.getByTestId('cy-stall')
    expect(warning.closest('[role="status"]')).not.toBeNull()
    expect(warning).toHaveTextContent(
      '3 turns left: the round ends unless someone draws from the deck or sells.',
    )
  })

  it('stays quiet while the no-progress count is far from the limit', () => {
    const { rerender, fixture } = renderScenario('stalled')
    for (const turns of [0, 13, 20]) {
      rerender(
        <CentralYard
          state={{ ...fixture.state, no_progress_turns: turns }}
          currentPlayerId={fixture.currentPlayerId}
          localPlayerId={fixture.localPlayerId}
          onMove={vi.fn()}
          disabled={false}
          isOver={false}
          players={fixture.players}
        />,
      )
      expect(screen.queryByTestId('cy-stall')).not.toBeInTheDocument()
    }
    rerender(
      <CentralYard
        state={{ ...fixture.state, no_progress_turns: 19 }}
        currentPlayerId={fixture.currentPlayerId}
        localPlayerId={fixture.localPlayerId}
        onMove={vi.fn()}
        disabled={false}
        isOver={false}
        players={fixture.players}
      />,
    )
    expect(screen.getByTestId('cy-stall')).toHaveTextContent('1 turn left')
  })
})

describe('CentralYard keyboard shortcuts', () => {
  afterEach(() => HotkeyManager.resetInstance())

  it('makes the selected play with Enter', async () => {
    const user = userEvent.setup()
    const { onMove } = renderScenario('mid')
    await user.click(market().getAllByRole('button', { name: 'Shivs' })[0])
    act(() => (document.activeElement as HTMLElement | null)?.blur())
    await user.keyboard('{Enter}')
    expect(onMove).toHaveBeenCalledWith({ action: 'take_good', slot: 2 })
  })

  it('does nothing on Enter without a complete selection', async () => {
    const user = userEvent.setup()
    const { onMove } = renderScenario('mid')
    await user.keyboard('{Enter}')
    expect(onMove).not.toHaveBeenCalled()
  })

  it('takes the guards with G', async () => {
    const user = userEvent.setup()
    const { onMove } = renderScenario('start')
    await user.keyboard('g')
    expect(onMove).toHaveBeenCalledWith({ action: 'take_guards' })
  })

  it('selects hand cards by number', async () => {
    const user = userEvent.setup()
    renderScenario('sellBonus')
    await user.keyboard('1')
    expect(hand().getAllByRole('button', { name: /Selected/ })).toHaveLength(1)
  })
})
