import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { forgedProvenanceFixture } from '@/features/devtools/games-preview/forgedProvenanceFixtures'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import { ForgedProvenance } from '../ForgedProvenance'
import { forgedProvenanceSummary } from '../MatchSummary'
import type { ForgedProvenanceState } from '../types'

function renderFixture(
  scenario: string,
  edit: (s: ForgedProvenanceState) => void = () => {},
  overrides: { currentPlayerId?: string; phase?: null; disabled?: boolean } = {},
  onMove = vi.fn(() => Promise.resolve(true)),
) {
  const f = forgedProvenanceFixture(scenario)
  edit(f.state)
  const utils = render(
    <ForgedProvenance
      state={f.state}
      currentPlayerId={overrides.currentPlayerId ?? f.currentPlayerId}
      localPlayerId={f.localPlayerId}
      onMove={onMove}
      disabled={overrides.disabled ?? f.disabled}
      isOver={f.isOver}
      players={f.players}
      phase={'phase' in overrides ? overrides.phase : f.phase}
    />,
  )
  return { ...utils, onMove, fixture: f }
}

describe('ForgedProvenance', () => {
  afterEach(() => useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } }))

  it('places the opening crate after picking it, and says who still owes one', async () => {
    const user = userEvent.setup()
    const { onMove } = renderFixture('start')
    expect(screen.getByTestId('fp-status')).toHaveAttribute('aria-live', 'polite')
    expect(screen.getByTestId('fp-status')).toHaveTextContent('Place your opening crate')
    expect(screen.getByTestId('fp-place')).toBeDisabled()
    // Rivals who committed show it, never what they placed.
    expect(screen.getByTestId('fp-seat-p-ada')).toHaveTextContent('Placed')
    await user.click(screen.getByTestId('fp-hand-forgery'))
    expect(screen.getByTestId('fp-hand-forgery')).toHaveAttribute('aria-pressed', 'true')
    await user.click(screen.getByTestId('fp-place'))
    expect(onMove).toHaveBeenCalledWith({ action: 'place', tile: 'forgery' })
  })

  it('waits once its own opening crate is committed', () => {
    const f = forgedProvenanceFixture('start')
    const phase = f.phase ? { ...f.phase, own_move: { action: 'place', tile: 'relic' } } : null
    render(
      <ForgedProvenance
        state={f.state}
        currentPlayerId=''
        localPlayerId={f.localPlayerId}
        onMove={vi.fn()}
        disabled={false}
        isOver={false}
        players={f.players}
        phase={phase}
      />,
    )
    expect(screen.getByTestId('fp-status')).toHaveTextContent('You placed the Authentic Relic')
    expect(screen.queryByTestId('fp-place')).not.toBeInTheDocument()
  })

  it('adds a crate or opens the bidding in placement', async () => {
    const user = userEvent.setup()
    const { onMove } = renderFixture('mid')
    expect(screen.getByTestId('fp-status')).toHaveTextContent('add a crate or open the bidding')
    // Six crates on the floor plus two... the input is capped to the table.
    const amount = screen.getByLabelText('Bid')
    expect(amount).toHaveAttribute('max', '9')
    await user.clear(amount)
    await user.type(amount, '3')
    await user.click(screen.getByTestId('fp-bid'))
    expect(onMove).toHaveBeenCalledWith({ action: 'bid', amount: 3 })
  })

  it('must bid with no crate left in hand', () => {
    renderFixture('mid', s => {
      s.hands['p-local'] = []
      s.hand_counts['p-local'] = 0
    })
    expect(screen.getByTestId('fp-controls')).toHaveTextContent('you must bid')
    expect(screen.queryByTestId('fp-place')).toBeDisabled()
  })

  it('raises or passes in the bidding', async () => {
    const user = userEvent.setup()
    const { onMove } = renderFixture('myTurn')
    expect(screen.getByTestId('fp-status')).toHaveTextContent('Raise or pass: ada bid 2')
    expect(screen.getByTestId('fp-bid')).toHaveTextContent('Raise to 3')
    await user.click(screen.getByTestId('fp-pass'))
    expect(onMove).toHaveBeenCalledWith({ action: 'pass' })
  })

  it('offers rival stacks as reveal targets to the appraiser', async () => {
    const user = userEvent.setup()
    const { onMove } = renderFixture(
      'opponentTurn',
      s => {
        s.appraiser = 'p-local'
        s.reveals = [{ owner: 'p-local', tile: 'relic' }]
        s.stack_counts['p-local'] = 0
        s.stacks['p-local'] = []
      },
      { currentPlayerId: 'p-local', disabled: false },
    )
    const target = screen.getByRole('button', { name: /Reveal the top crate of ada's stack/ })
    // Never the own stack, never an empty one.
    expect(screen.queryByTestId('fp-reveal-p-local')).not.toBeInTheDocument()
    expect(screen.queryByTestId('fp-reveal-p-bot')).not.toBeInTheDocument()
    expect(screen.getByTestId('fp-reveal-p-lin')).toBeEnabled()
    await user.click(target)
    expect(onMove).toHaveBeenCalledWith({ action: 'reveal', owner: 'p-ada' })
  })

  it('marks legal targets only when hints are on', () => {
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, show_move_hints: true } })
    renderFixture('start')
    expect(screen.getByTestId('fp-hand-relic')).toHaveAccessibleName(/You can place it/)
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, show_move_hints: false } })
  })

  it('announces reveals in words', () => {
    renderFixture('opponentTurn')
    expect(screen.getByTestId('fp-status')).toHaveTextContent(
      'appraiser appraises 4: 2 more crates',
    )
    expect(screen.getByTestId('fp-last-action')).toHaveTextContent(
      'appraiser opened a crate of ada: Authentic Relic',
    )
    const ada = screen.getByTestId('fp-stack-p-ada')
    expect(ada).toHaveAccessibleName(/Revealed: Authentic Relic/)
  })

  it('asks the appraiser for the lost crate in a dialog, never naming it to others', async () => {
    const user = userEvent.setup()
    const lost = (s: ForgedProvenanceState) => {
      s.phase = 'discard'
      s.appraiser = 'p-local'
      s.hands['p-local'] = ['relic', 'relic', 'forgery']
    }
    const { onMove } = renderFixture('myTurn', lost)
    const dialog = screen.getByRole('dialog', { name: 'Choose the crate you lose' })
    await user.click(within(dialog).getByTestId('fp-lose-relic'))
    expect(onMove).toHaveBeenCalledWith({ action: 'discard', tile: 'relic' })
  })

  it('hides the lost crate dialog and reopens it from the status bar', async () => {
    const user = userEvent.setup()
    renderFixture('myTurn', s => {
      s.phase = 'discard'
      s.appraiser = 'p-local'
    })
    await user.click(screen.getByTestId('fp-discard-later'))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    await user.click(screen.getByTestId('fp-discard-open'))
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })

  it('names the lost tile only to the appraiser', () => {
    const lastLost = (appraiser: string, tile: '' | 'forgery') => (s: ForgedProvenanceState) => {
      s.last_appraisal = {
        round: 2,
        appraiser,
        bid: 3,
        reveals: [{ owner: appraiser, tile: 'forgery' }],
        success: false,
        forgery_owner: appraiser,
        lost: true,
        lost_tile: tile,
        eliminated: false,
      }
    }
    const { unmount } = renderFixture('mid', lastLost('p-local', 'forgery'))
    expect(screen.getByTestId('fp-last-action')).toHaveTextContent('You lost your Cursed Forgery')
    unmount()
    renderFixture('mid', lastLost('p-ada', ''))
    expect(screen.getByTestId('fp-last-action')).toHaveTextContent('ada lost a crate.')
    expect(screen.getByTestId('fp-last-action')).not.toHaveTextContent(/Relic|Forgery\./)
  })

  it('keeps a crate lost at random in a dialog until its loser closes it', async () => {
    const user = userEvent.setup()
    const lostTo = (owner: string) => (s: ForgedProvenanceState) => {
      s.last_appraisal = {
        round: 2,
        appraiser: 'p-local',
        bid: 3,
        reveals: [{ owner, tile: 'forgery' }],
        success: false,
        forgery_owner: owner,
        lost: true,
        lost_tile: 'relic',
        eliminated: false,
      }
    }
    const { unmount } = renderFixture('mid', lostTo('p-ada'))
    const dialog = screen.getByRole('dialog', { name: "ada's Cursed Forgery cost you a crate" })
    expect(dialog).toHaveAccessibleDescription('You lost an Authentic Relic. Only you know.')
    await user.click(screen.getByRole('button', { name: 'Got it' }))
    expect(screen.queryByTestId('reveal-dialog')).not.toBeInTheDocument()
    unmount()
    // A loss to the appraiser's own forgery was their own choice: no reveal.
    renderFixture('mid', lostTo('p-local'))
    expect(screen.queryByTestId('reveal-dialog')).not.toBeInTheDocument()
  })

  it('says only that a crate was lost once a finished game has hidden which', () => {
    // A finished session serves lost_tile empty to every reader, the
    // appraiser included, and the replay renders with no local player.
    const f = forgedProvenanceFixture('mid')
    f.state.last_appraisal = {
      round: 2,
      appraiser: f.localPlayerId,
      bid: 3,
      reveals: [{ owner: 'p-ada', tile: 'forgery' }],
      success: false,
      forgery_owner: 'p-ada',
      lost: true,
      lost_tile: '',
      eliminated: false,
    }
    for (const viewer of [f.localPlayerId, '']) {
      const { unmount } = render(
        <ForgedProvenance
          state={f.state}
          currentPlayerId=''
          localPlayerId={viewer}
          onMove={vi.fn()}
          disabled={true}
          isOver={true}
          players={f.players}
        />,
      )
      expect(screen.getByTestId('fp-last-action')).toHaveTextContent(/lost a crate\./)
      expect(screen.getByTestId('fp-last-action')).not.toHaveTextContent(/Relic|Only you know/)
      unmount()
    }
  })

  it('lets an eliminated appraiser choose the next starter', async () => {
    const user = userEvent.setup()
    const { onMove } = renderFixture('myTurn', s => {
      s.phase = 'choose_starter'
      s.appraiser = 'p-local'
      s.eliminated = ['p-local']
      s.hands['p-local'] = []
    })
    expect(screen.getByTestId('fp-pick-starter')).toHaveTextContent(
      'Pick who starts the next round at the table',
    )
    await user.click(screen.getByRole('button', { name: 'lin starts the next round' }))
    expect(onMove).toHaveBeenCalledWith({ action: 'choose_starter', player: 'p-lin' })
  })

  it('shows public counts for every rival', () => {
    renderFixture('mid')
    const kai = screen.getByTestId('fp-seat-p-kai')
    expect(within(kai).getByRole('img', { name: 'Crates owned: 1 of 4' })).toBeInTheDocument()
    const ada = screen.getByTestId('fp-seat-p-ada')
    expect(
      within(ada).getByRole('img', { name: 'Authentication Seals: 1 of 2' }),
    ).toBeInTheDocument()
  })

  it('summarises the end with the winner first', () => {
    const f = forgedProvenanceFixture('gameOver')
    const Body = forgedProvenanceSummary.Body
    if (!Body) throw new Error('no summary body')
    render(
      <Body
        state={f.state}
        result={{ winnerId: 'p-local', isDraw: false, team: null }}
        localPlayerId='p-local'
        getUsername={id => id}
      />,
    )
    const rows = screen.getAllByRole('listitem')
    expect(rows[0]).toHaveTextContent('You')
    expect(rows[0]).toHaveTextContent('Winner')
  })
})
