import { HotkeyManager } from '@tanstack/react-hotkeys'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { protocolFixture } from '@/features/devtools/games-preview/protocolFixtures'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import { ContainmentProtocol } from '../ContainmentProtocol'

function renderScenario(scenario: string, onMove = vi.fn(() => Promise.resolve(true))) {
  const f = protocolFixture(scenario)
  const utils = render(
    <ContainmentProtocol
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

describe('ContainmentProtocol', () => {
  afterEach(() => useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } }))

  it('marks teammate cards that extend a stack only while move hints are on', () => {
    const { fixture, unmount } = renderScenario('mid')
    const playable = (c: { color: string; value: number }) =>
      c.value === (fixture.state.stacks[c.color] ?? 0) + 1
    const hand = Object.entries(fixture.state.hands).find(
      ([pid, cards]) => pid !== fixture.localPlayerId && cards.some(playable),
    )
    expect(hand).toBeDefined()
    const [pid, cards] = hand as [string, { id: number; color: string; value: number }[]]
    const card = cards.find(playable) as { id: number }
    const pose = () => screen.getByTestId(`cp-card-${card.id}`).closest('[data-card-pose]')
    expect(pose()).toHaveAttribute('data-hint')
    expect(screen.getByTestId(`cp-card-${card.id}`)).toHaveAccessibleName(/Playable now/)
    expect(screen.getByTestId(`cp-hand-${pid}`)).toBeInTheDocument()
    unmount()

    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, show_move_hints: false } })
    renderScenario('mid')
    expect(pose()).not.toHaveAttribute('data-hint')
  })

  it('shows teammates face up and the own hand face down with its clue knowledge', () => {
    renderScenario('mid')
    const ada = within(screen.getByTestId('cp-hand-p-ada'))
    expect(ada.getByRole('img', { name: /^Yellow 1\. oldest/ })).toBeInTheDocument()

    const own = screen.getByTestId('cp-own-card-0')
    expect(own).toHaveAccessibleName(/Card 1\. oldest\. Clues: may be Red; value 1, 2, 3, 4, 5/)
    expect(own).not.toHaveTextContent(/RED 1|Red 1/)
    expect(screen.getByTestId('cp-own-card-2')).toHaveAccessibleName(/value 3/)
  })

  it('shows tokens, faults, deck and the score', () => {
    renderScenario('mid')
    expect(screen.getByTestId('cp-scan-tokens')).toHaveAccessibleName('Scan tokens: 3 of 8')
    expect(screen.getByTestId('cp-faults')).toHaveAccessibleName('Voltage faults: 1 of 3')
    expect(screen.getByTestId('cp-deck')).toHaveTextContent('Module deck: 21 cards')
    expect(screen.getByTestId('cp-score')).toHaveTextContent('Score 5/25')
    expect(screen.queryByTestId('cp-final-round')).not.toBeInTheDocument()
  })

  it('gives a clue: legal options only, preview of touched cards, then the move', async () => {
    const user = userEvent.setup()
    const { onMove } = renderScenario('mid')
    await user.click(screen.getByRole('button', { name: 'Scan lin' }))
    // Lin holds G3, W4, Y2 and B5: no red card, no 1.
    expect(screen.getByTestId('cp-clue-RED')).toBeDisabled()
    expect(screen.getByTestId('cp-clue-1')).toBeDisabled()
    expect(screen.getByTestId('cp-give-clue')).toBeDisabled()

    await user.click(screen.getByTestId('cp-clue-GREEN'))
    expect(screen.getByTestId('cp-card-12')).toHaveAttribute('data-highlighted', 'true')
    expect(screen.getByTestId('cp-card-13')).toHaveAttribute('data-highlighted', 'false')
    expect(screen.getByTestId('cp-give-clue')).toHaveTextContent('points at 1 card')

    await user.click(screen.getByTestId('cp-give-clue'))
    expect(onMove).toHaveBeenCalledWith({ action: 'clue', target: 'p-lin', color: 'GREEN' })
  })

  it("puts a teammate's cards under the same pick button as their avatar", () => {
    renderScenario('mid')
    const pick = screen.getByRole('button', { name: 'Scan lin' })
    const seat = pick.closest('[data-seat-target]')
    expect(seat).not.toBeNull()
    // A teammate is picked by touching their cards, not only their avatar.
    expect(seat).toContainElement(screen.getByTestId('cp-card-12'))
    expect(seat).toContainElement(screen.getByTestId('cp-hand-p-lin').querySelector('header'))
  })

  it('lists the clue colors on one row and the values on another', async () => {
    const user = userEvent.setup()
    renderScenario('mid')
    await user.click(screen.getByRole('button', { name: 'Scan lin' }))
    const colors = within(screen.getByTestId('cp-clue-colors')).getAllByRole('button')
    const values = within(screen.getByTestId('cp-clue-values')).getAllByRole('button')
    expect(colors.length).toBeGreaterThan(0)
    expect(values).toHaveLength(5)
    expect(colors.every(b => b.dataset.color)).toBe(true)
    expect(values.every(b => !b.dataset.color)).toBe(true)
  })

  it('plays and discards a selected own card', async () => {
    const user = userEvent.setup()
    const { onMove } = renderScenario('mid')
    expect(screen.getByTestId('cp-play')).toBeDisabled()
    await user.click(screen.getByTestId('cp-own-card-0'))
    expect(screen.getByTestId('cp-own-card-0')).toHaveAttribute('aria-pressed', 'true')
    await user.click(screen.getByTestId('cp-play'))
    expect(onMove).toHaveBeenCalledWith({ action: 'play', card_id: 0 })
  })

  it('still reads as the own turn while the own move is being sent', async () => {
    const user = userEvent.setup()
    // The move never resolves: it stays in flight for the rest of the test.
    const onMove = vi.fn(() => new Promise<boolean>(() => {}))
    const { rerender, fixture: f } = renderScenario('mid', onMove)
    const status = screen.getByTestId('cp-status')
    expect(status).toHaveTextContent('Your turn')

    await user.click(screen.getByTestId('cp-own-card-0'))
    await user.click(screen.getByTestId('cp-play'))
    // The game page disables the renderer until the move request settles.
    rerender(
      <ContainmentProtocol
        state={f.state}
        currentPlayerId={f.currentPlayerId}
        localPlayerId={f.localPlayerId}
        onMove={onMove}
        disabled={true}
        isOver={f.isOver}
        players={f.players}
      />,
    )
    expect(status).toHaveTextContent('Your turn')
    expect(status).not.toHaveTextContent(/'s turn/)
  })

  it('refuses a discard with all 8 scan tokens in the supply', async () => {
    const user = userEvent.setup()
    renderScenario('start')
    await user.click(screen.getByTestId('cp-own-card-1'))
    expect(screen.getByTestId('cp-discard')).toBeDisabled()
    expect(screen.getAllByText(/cannot discard/).length).toBeGreaterThan(0)
  })

  it('announces the final round', () => {
    renderScenario('finalRound')
    expect(screen.getByTestId('cp-final-round')).toHaveTextContent('Final round: 3 turns left')
  })

  it('shows the team result and rating at the end', () => {
    renderScenario('victory')
    const debrief = within(screen.getByTestId('cp-debrief'))
    expect(debrief.getByRole('heading')).toHaveTextContent('Protocol complete')
    expect(debrief.getByText('Team score 25/25')).toBeInTheDocument()
    expect(screen.getByTestId('cp-rating')).toHaveTextContent(
      'Legendary (absolute perfection; the audience will never forget this night)',
    )
    expect(screen.queryByTestId('cp-play')).not.toBeInTheDocument()
  })

  it('shows a defeat as a detonation with score 0', () => {
    renderScenario('defeat')
    expect(screen.getByTestId('cp-debrief')).toHaveAttribute('data-outcome', 'defeat')
    expect(screen.getByTestId('cp-rating')).toHaveTextContent('Horrible (the spectators boo)')
  })

  it('shows spectators every hand face down, without actions', () => {
    renderScenario('spectator')
    expect(screen.queryByTestId('cp-own-hand')).not.toBeInTheDocument()
    expect(screen.queryByTestId('seat-target-p-ada')).not.toBeInTheDocument()
    const ada = within(screen.getByTestId('cp-hand-p-ada'))
    expect(ada.getAllByRole('img', { name: /^Card \d/ })).toHaveLength(4)
  })

  it('shows no debrief when the platform ended the game early', () => {
    const f = protocolFixture('mid')
    render(
      <ContainmentProtocol
        state={f.state}
        currentPlayerId={f.currentPlayerId}
        localPlayerId={f.localPlayerId}
        onMove={vi.fn()}
        disabled={true}
        isOver={true}
        players={f.players}
      />,
    )
    expect(screen.queryByTestId('cp-debrief')).not.toBeInTheDocument()
    expect(screen.queryByTestId('cp-play')).not.toBeInTheDocument()
  })

  it('groups the discard pile by color', () => {
    renderScenario('mid')
    const pile = within(screen.getByTestId('cp-discard-pile'))
    expect(pile.getByLabelText('Red: 4')).toBeInTheDocument()
    expect(pile.getByLabelText('Green: none')).toBeInTheDocument()
  })
})

describe('ContainmentProtocol keyboard shortcuts', () => {
  afterEach(() => HotkeyManager.resetInstance())

  it('picks an own card by number and plays it with Enter', async () => {
    const user = userEvent.setup()
    const { onMove } = renderScenario('mid')
    await user.keyboard('1')
    expect(screen.getByTestId('cp-own-card-0')).toHaveAttribute('aria-pressed', 'true')
    await user.keyboard('{Enter}')
    expect(onMove).toHaveBeenCalledWith({ action: 'play', card_id: 0 })
  })

  it('discards with X only when a discard is allowed', async () => {
    const user = userEvent.setup()
    const { onMove } = renderScenario('start')
    await user.keyboard('2x')
    expect(onMove).not.toHaveBeenCalled()
  })
})
