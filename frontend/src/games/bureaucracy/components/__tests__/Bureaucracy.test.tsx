import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { bureaucracyFixture } from '@/features/devtools/games-preview/bureaucracyFixtures'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import { Bureaucracy } from '../Bureaucracy'
import type { BureaucracyState } from '../types'

function renderFixture(
  scenario: string,
  edit: (s: BureaucracyState) => void = () => {},
  onMove = vi.fn(() => Promise.resolve(true)),
) {
  const f = bureaucracyFixture(scenario)
  edit(f.state)
  const utils = render(
    <Bureaucracy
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

describe('Bureaucracy', () => {
  afterEach(() => useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } }))

  it('lets the receiver judge or look, and announces the chain', async () => {
    const user = userEvent.setup()
    const { onMove } = renderFixture('mid')
    expect(screen.getByTestId('bu-status')).toHaveAttribute('aria-live', 'polite')
    expect(screen.getByTestId('bu-status')).toHaveTextContent('You received a “Subpoena”')
    expect(screen.getByTestId('bu-last-action')).toHaveTextContent(
      'clerk passed a dossier to You: “Subpoena”',
    )
    // Lin and Moe are not involved yet: looking is allowed.
    expect(screen.getByTestId('bu-look')).toBeEnabled()
    await user.click(screen.getByTestId('bu-judge-false'))
    expect(onMove).toHaveBeenCalledWith({ action: 'judge', verdict: 'false' })
  })

  it('forces a verdict once everyone else is involved', () => {
    renderFixture('mid', s => {
      if (s.round) s.round.involved = [...s.players]
    })
    expect(screen.getByTestId('bu-look')).toBeDisabled()
    expect(screen.getByTestId('bu-respond')).toHaveTextContent('you must judge')
  })

  it('composes an offer: a card, a recipient and a declaration', async () => {
    const user = userEvent.setup()
    const { onMove } = renderFixture('myTurn')
    expect(screen.queryByTestId('bu-composer')).toBeInTheDocument()
    expect(screen.getByTestId('bu-send')).toBeDisabled()
    const hand = screen.getByRole('group', { name: /Your hand, 10 dossiers/ })
    await user.click(within(hand).getAllByRole('button', { name: /Tax Audit/ })[0])
    // The recipient is picked at their seat.
    await user.click(screen.getByRole('button', { name: 'Pass to ada' }))
    expect(screen.getByTestId('seat-target-p-ada')).toHaveAttribute('aria-pressed', 'true')
    await user.click(screen.getByTestId('bu-declare-asset_seizure'))
    expect(screen.getByTestId('bu-send')).toHaveTextContent('Pass to ada as Asset Seizure')
    await user.click(screen.getByTestId('bu-send'))
    expect(onMove).toHaveBeenCalledWith({
      action: 'offer',
      card_id: 0,
      to: 'p-ada',
      declared: 'asset_seizure',
    })
  })

  it('passes on only to players not involved, showing the card it looked at', async () => {
    const user = userEvent.setup()
    const { onMove } = renderFixture('mid', s => {
      s.phase = 'pass_on'
      if (s.round) {
        s.round.card = { id: 39, type: 'subpoena' }
        s.round.seen_by = [...s.round.seen_by, 'p-local']
      }
    })
    expect(screen.getByTestId('bu-composer')).toHaveTextContent('You looked: it is a Subpoena')
    // Seats the card already went through are blocked, and say why.
    expect(screen.getByRole('button', { name: 'ada: already had this dossier' })).toBeDisabled()
    expect(screen.getByTestId('seat-target-p-bot')).toBeDisabled()
    await user.click(screen.getByTestId('seat-target-p-lin'))
    await user.click(screen.getByTestId('bu-declare-tax_audit'))
    await user.click(screen.getByTestId('bu-send'))
    expect(onMove).toHaveBeenCalledWith({ action: 'pass_on', to: 'p-lin', declared: 'tax_audit' })
  })

  it('picks the only player the card can still go to', async () => {
    const user = userEvent.setup()
    const { onMove } = renderFixture('mid', s => {
      s.phase = 'pass_on'
      if (s.round) {
        s.round.card = { id: 39, type: 'subpoena' }
        s.round.seen_by = [...s.round.seen_by, 'p-local']
        s.round.involved = [...s.round.involved, 'p-moe']
      }
    })
    expect(screen.getByTestId('seat-target-p-lin')).toHaveAttribute('aria-pressed', 'true')
    await user.click(screen.getByTestId('bu-declare-tax_audit'))
    await user.click(screen.getByTestId('bu-send'))
    expect(onMove).toHaveBeenCalledWith({ action: 'pass_on', to: 'p-lin', declared: 'tax_audit' })
  })

  it('names every tray in words and marks a stack one away from a sanction', () => {
    renderFixture('mid')
    expect(screen.getByTestId('bu-tray-p-lin')).toHaveAccessibleName(
      'Liability Tray of lin: 1 Health Violation, 3 Subpoena (one away from a sanction)',
    )
    expect(screen.getByTestId('bu-tray-self')).toHaveAccessibleName(
      'Liability Tray of yours: 1 Health Violation, 1 Bribery Probe',
    )
  })

  it('hints a declaration no unplaced copy can back, only while hints are on', () => {
    const allSeen = (s: BureaucracyState) => {
      s.trays['p-moe'] = [0, 4, 5, 6, 7].map(k => ({ id: 32 + k, type: 'subpoena' as const }))
    }
    const { unmount } = renderFixture('mid', allSeen)
    expect(screen.getByTestId('bu-judge-false')).toHaveAccessibleName(
      /Every Subpoena is accounted for/,
    )
    unmount()
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, show_move_hints: false } })
    renderFixture('mid', allSeen)
    expect(screen.getByTestId('bu-judge-false')).toHaveAccessibleName("It's false")
  })

  it('shows a spectator no hand and no card in play', () => {
    renderFixture('spectator')
    expect(screen.queryByTestId('bu-own-seat')).not.toBeInTheDocument()
    expect(screen.queryByTestId('bu-respond')).not.toBeInTheDocument()
    expect(screen.getByTestId('bu-desk')).toHaveTextContent('Round 15')
    // The card in play stays face down for a spectator.
    expect(
      within(screen.getByTestId('bu-desk')).getByRole('img', { name: /face-down/i }),
    ).toBeInTheDocument()
  })

  it('says how the game ended', () => {
    renderFixture('gameOver')
    expect(screen.getByTestId('bu-status')).toHaveTextContent(
      'lin is sanctioned: four Subpoena in the tray.',
    )
  })
})
