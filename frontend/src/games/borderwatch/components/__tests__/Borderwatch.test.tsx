import { HotkeyManager } from '@tanstack/react-hotkeys'
import { act, fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { borderwatchFixture } from '@/features/devtools/games-preview/borderwatchFixtures'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import { Borderwatch } from '../Borderwatch'
import type { BorderwatchState } from '../types'

vi.mock('@/features/game/top-bar-slot', () => ({
  useGameTopBarSlot: () => null,
}))

const ME = 'p-local'
const BOT = 'p-bot'

type Scenario = Parameters<typeof borderwatchFixture>[0]

function renderState(
  scenario: Scenario,
  edit: (s: BorderwatchState) => BorderwatchState = s => s,
  onMove = vi.fn(() => Promise.resolve(true)),
) {
  const f = borderwatchFixture(scenario)
  const utils = render(
    <Borderwatch
      state={edit(f.state)}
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

function hand() {
  return within(screen.getByTestId('card-hand'))
}

/** Every contested side of mine full, so troops have nowhere to go. */
function fillMySides(s: BorderwatchState): BorderwatchState {
  return {
    ...s,
    posts: s.posts.map(p => {
      if (p.owner) return p
      const cards = [...p.sides[ME].cards]
      while (cards.length < p.capacity) cards.push(`SLATE_${cards.length + 1}`)
      return { ...p, sides: { ...p.sides, [ME]: { ...p.sides[ME], cards } } }
    }),
  }
}

describe('Borderwatch', () => {
  // Move hints default to on; these cases cover the plain table.
  beforeEach(() =>
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, show_move_hints: false } }),
  )

  it('renders nine posts with both sides and per-post slots', () => {
    renderState('mid')
    for (let i = 0; i < 9; i++) {
      expect(screen.getByTestId(`bw-post-${i}`)).toBeInTheDocument()
      expect(screen.getByTestId(`bw-side-${i}-me`)).toBeInTheDocument()
      expect(screen.getByTestId(`bw-side-${i}-opp`)).toBeInTheDocument()
    }
    expect(screen.getByTestId('bw-post-2')).toHaveAttribute(
      'aria-label',
      expect.stringContaining(
        'Your side: Crimson 9, Crimson 8, Crimson 7, Royal Phalanx complete 24.',
      ),
    )
    expect(screen.getByTestId('bw-post-5')).toHaveAttribute(
      'aria-label',
      expect.stringContaining('Terrain: Trench.'),
    )
    expect(screen.getByTestId('bw-post-1')).toHaveAttribute(
      'aria-label',
      expect.stringContaining('secured by marshal'),
    )
    // Markers without an action are still focusable, so keyboard users get
    // the owner tooltip; the name stays out of the marker itself.
    const marker = screen.getByTestId('bw-marker-1')
    expect(marker).toHaveAttribute('tabindex', '0')
    expect(marker).toHaveAttribute('aria-label', expect.stringContaining('secured by marshal'))
    expect(marker).not.toHaveTextContent('marshal')
  })

  // postStates has one post per state: empty, fought over, claimable by me,
  // claimable by the opponent, secured by me, secured by the opponent,
  // Blizzard and Trench (secured by the opponent).
  it.each([
    [0, 'Post 1, contested.', undefined, 'contested'],
    [1, 'Post 2, contested.', undefined, 'contested'],
    [3, 'Post 4, contested. marshal can claim it.', undefined, 'contested'],
    [4, 'Post 5, secured by you.', 'self', 'self'],
    [5, 'Post 6, secured by marshal.', 'opp', 'opp'],
    [6, 'Post 7, contested. · Blizzard', undefined, 'contested'],
    [7, 'Post 8, secured by marshal. · Trench', 'opp', 'opp'],
  ])('labels the post %i marker "%s"', (i, label, owner, control) => {
    renderState('postStates')
    const marker = screen.getByTestId(`bw-marker-${i}`)
    expect(marker).toHaveAttribute('role', 'img')
    expect(marker).toHaveAttribute('aria-label', label)
    expect(screen.getByTestId(`bw-marker-tip-${i}`)).toHaveTextContent(label)
    if (owner) expect(marker).toHaveAttribute('data-owner', owner)
    else expect(marker).not.toHaveAttribute('data-owner')
    expect(marker.querySelector('svg')).toHaveAttribute('data-control', control)
  })

  it('makes the marker of a post I can claim the claim button', () => {
    renderState('postStates')
    const claim = screen.getByTestId('bw-claim-2')
    expect(claim.tagName).toBe('BUTTON')
    expect(claim).toHaveAccessibleName('Claim post 3')
    expect(claim).toHaveAccessibleDescription('Post 3, contested. You can claim it now.')
    expect(claim.querySelector('svg')).toHaveAttribute('data-claim', 'self')
    expect(screen.getByTestId('bw-post-2')).toHaveAttribute(
      'aria-label',
      expect.stringContaining('Post 3, contested. You can claim it now.'),
    )
    expect(screen.getByTestId('bw-post-3')).toHaveAttribute(
      'aria-label',
      expect.stringContaining('marshal can claim it.'),
    )
  })

  it('drops "now" when my claimable post has no claim on offer', () => {
    renderState('postStates', s => ({ ...s, phase: 'draw' }))
    expect(screen.queryAllByTestId(/^bw-claim-/)).toHaveLength(0)
    expect(screen.getByTestId('bw-marker-2')).toHaveAttribute(
      'aria-label',
      'Post 3, contested. You can claim it.',
    )
  })

  it('names the bottom player when a spectator sees a claimable post', () => {
    const { fixture } = renderState('spectator', s => ({
      ...s,
      posts: s.posts.map((p, i) => (i === 0 ? { ...p, owner: '', claimable_by: s.players[1] } : p)),
    }))
    const bottom = fixture.players.find(p => p.id === fixture.state.players[1])
    const marker = screen.getByTestId('bw-marker-0')
    expect(marker.getAttribute('aria-label')).toMatch(
      new RegExp(`^Post 1, contested\\. ${bottom?.username} can claim it\\.`),
    )
    expect(marker.querySelector('svg')).toHaveAttribute('data-claim', 'self')
  })

  it('cascades board cards with the hand card face, oldest first', () => {
    renderState('mid')
    const side = screen.getByTestId('bw-side-2-me')
    // Same face as the hand: the name and the corner index.
    expect(screen.getByTestId('bw-side-2-me-card-0')).toHaveTextContent('Crimson 9')
    expect(screen.getByTestId('bw-side-2-me-card-2')).toHaveTextContent('Crimson 7')
    expect(side).toHaveAttribute('data-count', '3')
    expect(screen.getByTestId('bw-side-2-me-card-2').getAttribute('style')).toContain('--i: 2')
  })

  it('wraps the board in a zoomable stage', () => {
    renderState('mid')
    expect(screen.getByRole('group', { name: 'Border Posts' })).toHaveAttribute('tabindex', '0')
    expect(screen.getByTestId('bw-stage-zoom-in')).toBeInTheDocument()
    expect(screen.getByTestId('bw-stage-fit')).toBeDisabled()
  })

  it('plays a troop on a post', async () => {
    const user = userEvent.setup()
    const { onMove } = renderState('mid')
    await user.click(hand().getByRole('button', { name: 'Crimson 6' }))
    expect(screen.getByTestId('bw-hint')).toHaveTextContent(
      'Choose a highlighted side for Crimson 6.',
    )
    // Post 3 (index 2) is full on my side: not offered.
    expect(screen.getByTestId('bw-side-2-me').tagName).toBe('DIV')
    await user.click(screen.getByRole('button', { name: /^Place Crimson 6 on post 5\./ }))
    expect(onMove).toHaveBeenCalledWith({ action: 'play', card: 'CRIMSON_6', post: 4 })
  })

  it('shows the claim button only on posts claimable by me', async () => {
    const user = userEvent.setup()
    const { onMove } = renderState('claimable')
    expect(screen.getAllByTestId(/^bw-claim-/)).toHaveLength(1)
    await user.click(screen.getByTestId('bw-claim-2'))
    expect(onMove).toHaveBeenCalledWith({ action: 'claim', post: 2 })
  })

  it('hides claims when the opponent may claim, or outside the claim phase', () => {
    const { unmount } = renderState('claimable', s => ({
      ...s,
      posts: s.posts.map((p, i) => (i === 2 ? { ...p, claimable_by: BOT } : p)),
    }))
    expect(screen.queryAllByTestId(/^bw-claim-/)).toHaveLength(0)
    unmount()
    renderState('claimable', s => ({ ...s, phase: 'draw' }))
    expect(screen.queryAllByTestId(/^bw-claim-/)).toHaveLength(0)
  })

  it('ambushes an opponent card', async () => {
    const user = userEvent.setup()
    const { onMove } = renderState('ordersTargeting')
    await user.click(hand().getByRole('button', { name: 'Ambush' }))
    // My own cards are not targets.
    expect(screen.getByTestId('bw-side-2-me-card-0').tagName).toBe('SPAN')
    await user.click(screen.getByRole('button', { name: 'Discard Slate 7 from post 8' }))
    expect(onMove).toHaveBeenCalledWith({
      action: 'play',
      card: 'ORD_AMBUSH',
      post: 7,
      target: 'SLATE_7',
    })
  })

  it('redeploys one of my cards to the discard pile', async () => {
    const user = userEvent.setup()
    const { onMove } = renderState('ordersTargeting')
    await user.click(hand().getByRole('button', { name: 'Redeploy' }))
    await user.click(screen.getByRole('button', { name: 'Move Crimson 9 from post 3' }))
    expect(screen.getByTestId('bw-hint')).toHaveTextContent('to move Crimson 9 to, or discard it')
    await user.click(screen.getByTestId('bw-redeploy-discard'))
    expect(onMove).toHaveBeenCalledWith({
      action: 'play',
      card: 'ORD_REDEPLOY',
      post: 2,
      target: 'CRIMSON_9',
      to_post: -1,
    })
  })

  it('redeploys a card to another post', async () => {
    const user = userEvent.setup()
    const { onMove } = renderState('ordersTargeting')
    await user.click(hand().getByRole('button', { name: 'Redeploy' }))
    await user.click(screen.getByRole('button', { name: 'Move Crimson 9 from post 3' }))
    // The source post is never a destination.
    expect(screen.getByTestId('bw-side-2-me').tagName).toBe('DIV')
    await user.click(screen.getByRole('button', { name: /^Move Crimson 9 to post 9\./ }))
    expect(onMove).toHaveBeenCalledWith({
      action: 'play',
      card: 'ORD_REDEPLOY',
      post: 2,
      target: 'CRIMSON_9',
      to_post: 8,
    })
  })

  it('takes an opponent troop with Defector, never a wild card', async () => {
    const user = userEvent.setup()
    const { onMove } = renderState('ordersTargeting')
    await user.click(hand().getByRole('button', { name: 'Defector' }))
    expect(screen.getByTestId('bw-side-0-opp-card-1').tagName).toBe('SPAN')
    await user.click(screen.getByRole('button', { name: 'Take Amber 2 from post 1' }))
    await user.click(screen.getByRole('button', { name: /^Move Amber 2 to post 5\./ }))
    expect(onMove).toHaveBeenCalledWith({
      action: 'play',
      card: 'ORD_DEFECTOR',
      post: 0,
      target: 'AMBER_2',
      to_post: 4,
    })
  })

  it('cancels a targeting flow with the button or Escape', async () => {
    const user = userEvent.setup()
    renderState('ordersTargeting')
    await user.click(hand().getByRole('button', { name: 'Ambush' }))
    expect(screen.getAllByRole('button', { name: /^Discard .* from post/ }).length).toBeGreaterThan(
      0,
    )
    await user.keyboard('{Escape}')
    expect(screen.queryAllByRole('button', { name: /^Discard .* from post/ })).toHaveLength(0)
    await user.click(hand().getByRole('button', { name: 'Ambush' }))
    await user.click(screen.getByTestId('bw-cancel'))
    expect(screen.queryByTestId('bw-cancel')).not.toBeInTheDocument()
  })

  it('keeps the targeting flow when Escape closes a dialog over the game', async () => {
    const user = userEvent.setup()
    renderState('ordersTargeting')
    await user.click(hand().getByRole('button', { name: 'Ambush' }))
    const dialog = document.createElement('div')
    dialog.setAttribute('role', 'dialog')
    dialog.setAttribute('aria-modal', 'true')
    const close = document.createElement('button')
    dialog.append(close)
    document.body.append(dialog)
    // Focus sits in the dialog, as it does in a real one.
    close.focus()
    try {
      await user.keyboard('{Escape}')
      expect(screen.getByTestId('bw-cancel')).toBeInTheDocument()
    } finally {
      dialog.remove()
    }
  })

  it('plays a Scout Report after confirming', async () => {
    const user = userEvent.setup()
    const { onMove } = renderState('ordersTargeting')
    await user.click(hand().getByRole('button', { name: 'Scout Report' }))
    await user.click(screen.getByTestId('bw-play-scout'))
    expect(onMove).toHaveBeenCalledWith({ action: 'play', card: 'ORD_SCOUT' })
  })

  it('puts a terrain card on a contested post marker', async () => {
    const user = userEvent.setup()
    const { onMove } = renderState('ordersTargeting', s => ({
      ...s,
      hands: { [ME]: ['ORD_BLIZZARD', 'CRIMSON_6'], [BOT]: [] },
      posts: s.posts.map(p => ({ ...p, blizzard: false })),
    }))
    await user.click(hand().getByRole('button', { name: 'Blizzard' }))
    // Secured posts are not offered.
    expect(screen.getByTestId('bw-marker-1').tagName).toBe('DIV')
    await user.click(screen.getByRole('button', { name: 'Put Blizzard on post 5' }))
    expect(onMove).toHaveBeenCalledWith({ action: 'play', card: 'ORD_BLIZZARD', post: 4 })
  })

  it('blocks order cards past the order limit and says why', () => {
    renderState('ordersTargeting', s => ({ ...s, orders_played: { [ME]: 3, [BOT]: 2 } }))
    expect(
      hand().getByRole('button', { name: 'Ambush Blocked by the order limit' }),
    ).toHaveAttribute('data-disabled', 'true')
    expect(screen.getByTestId('bw-order-limit')).toHaveTextContent(
      'you have played more Order cards than marshal',
    )
  })

  it('blocks a second Guard Champion', () => {
    renderState('ordersTargeting', s => ({
      ...s,
      champion_played: { [ME]: true, [BOT]: false },
    }))
    expect(
      hand().getByRole('button', {
        name: 'Guard Champion Blocked: you already played a Guard Champion',
      }),
    ).toBeInTheDocument()
  })

  it('chooses a deck in the draw phase', async () => {
    const user = userEvent.setup()
    const { onMove } = renderState('drawPhase')
    expect(screen.getByTestId('bw-hint')).toHaveTextContent('Draw a card')
    await user.click(screen.getByTestId('bw-draw-order'))
    expect(onMove).toHaveBeenCalledWith({ action: 'draw', deck: 'order' })
  })

  it('says the own move is sending instead of waiting for the player', async () => {
    const user = userEvent.setup()
    // The move never resolves: it stays in flight for the rest of the test.
    const onMove = vi.fn(() => new Promise<boolean>(() => {}))
    const { rerender, fixture: f } = renderState('drawPhase', s => s, onMove)
    await user.click(screen.getByTestId('bw-draw-order'))
    // The game page disables the renderer until the move request settles.
    rerender(
      <Borderwatch
        state={f.state}
        currentPlayerId={f.currentPlayerId}
        localPlayerId={f.localPlayerId}
        onMove={onMove}
        disabled={true}
        isOver={f.isOver}
        players={f.players}
      />,
    )
    expect(screen.getByTestId('bw-hint')).toHaveTextContent('Sending...')
    expect(screen.getByTestId('bw-hint')).not.toHaveTextContent('Waiting for')
  })

  it('says sending when the page disables the own turn after a state update', () => {
    // A server update can reset the local pending flag while the request is
    // still open: the page keeps the renderer disabled on the own turn.
    const f = borderwatchFixture('drawPhase')
    render(
      <Borderwatch
        state={f.state}
        currentPlayerId={f.currentPlayerId}
        localPlayerId={f.localPlayerId}
        onMove={vi.fn()}
        disabled={true}
        isOver={false}
        players={f.players}
      />,
    )
    expect(screen.getByTestId('bw-hint')).toHaveTextContent('Sending...')
  })

  it('uses scout_draw while a Scout Report is drawing', async () => {
    const user = userEvent.setup()
    const { onMove } = renderState('drawPhase', s => ({ ...s, phase: 'scout_draw', scout_left: 2 }))
    expect(screen.getByTestId('bw-hint')).toHaveTextContent('2 draws left')
    await user.click(screen.getByTestId('bw-draw-troop'))
    expect(onMove).toHaveBeenCalledWith({ action: 'scout_draw', deck: 'troop' })
  })

  it('selects the Scout Report return cards and their order', async () => {
    const user = userEvent.setup()
    const { onMove } = renderState('scoutReturn')
    const submit = screen.getByTestId('bw-scout-return')
    expect(submit).toBeDisabled()
    await user.click(hand().getByRole('button', { name: 'Crimson 5' }))
    expect(submit).toBeDisabled()
    await user.click(hand().getByRole('button', { name: 'Sapphire 6' }))
    expect(screen.getByTestId('bw-scout-order')).toHaveTextContent(
      'Top: Crimson 5 (Troop Deck) · Then: Sapphire 6 (Troop Deck)',
    )
    // A third pick is ignored: exactly two go back.
    await user.click(hand().getByRole('button', { name: 'Amber 3' }))
    await user.click(screen.getByTestId('bw-scout-swap'))
    await user.click(submit)
    expect(onMove).toHaveBeenCalledWith({
      action: 'scout_return',
      cards: ['SAPPHIRE_6', 'CRIMSON_5'],
    })
  })

  it('shows Pass only when no card can be played', async () => {
    const user = userEvent.setup()
    const { unmount } = renderState('mid')
    expect(screen.queryByTestId('bw-pass')).not.toBeInTheDocument()
    unmount()
    const { onMove } = renderState('mid', s =>
      fillMySides({ ...s, hands: { [ME]: ['CRIMSON_6', 'ORD_DEFECTOR'], [BOT]: [] } }),
    )
    expect(screen.getByTestId('bw-hint')).toHaveTextContent('No card in your hand can be played')
    await user.click(screen.getByTestId('bw-pass'))
    expect(onMove).toHaveBeenCalledWith({ action: 'pass' })
  })

  it('shows the opponent hand as a count only', () => {
    renderState('mid')
    const opp = screen.getByRole('group', { name: "marshal's hand, 7 cards" })
    expect(within(opp).queryAllByRole('button')).toHaveLength(0)
    expect(opp).not.toHaveTextContent(/Crimson|Sapphire|Emerald|Amber|Purple|Slate/)
    expect(screen.getByTestId('bw-opp-hand-orders')).toHaveAccessibleName('Order cards in hand: 1')
  })

  it('names each seat counter row once, with its count', () => {
    renderState('mid')
    expect(screen.getByTestId('bw-self-posts')).toHaveAccessibleName('Posts secured: 1 of 5')
    expect(screen.getByTestId('bw-opp-posts')).toHaveAccessibleName('Posts secured: 1 of 5')
    expect(screen.getByTestId('bw-self-orders')).toHaveAccessibleName('Orders played: 1')
    expect(screen.getByTestId('bw-opp-orders')).toHaveAccessibleName('Orders played: 3')
    expect(
      screen.getByTestId('bw-self-posts').querySelectorAll('[data-kind="post-self"]'),
    ).toHaveLength(1)
    expect(
      screen.getByTestId('bw-self-posts').querySelectorAll('[data-kind="post-open-self"]'),
    ).toHaveLength(4)
    expect(
      screen.getByTestId('bw-opp-posts').querySelectorAll('[data-kind="post-opp"]'),
    ).toHaveLength(1)
  })

  it('shows both decks in Orders mode and only the Troop Deck in Base mode', () => {
    const { unmount } = renderState('mid')
    expect(
      within(screen.getByTestId('bw-deck-troop')).getByTitle('Troop Deck, 13 cards'),
    ).toBeInTheDocument()
    expect(
      within(screen.getByTestId('bw-deck-order')).getByTitle('Order Deck, 4 cards'),
    ).toBeInTheDocument()
    unmount()
    renderState('start')
    expect(screen.getByTestId('bw-deck-troop')).toBeInTheDocument()
    expect(screen.queryByTestId('bw-deck-order')).not.toBeInTheDocument()
  })

  it('announces the last action politely', () => {
    renderState('mid')
    const live = screen.getByTestId('bw-announce')
    expect(live).toHaveAttribute('aria-live', 'polite')
    expect(live).toHaveTextContent('marshal played Slate 7 on post 8.')
  })

  it('shows the winner and reason at game over, without the action bar', () => {
    renderState('gameOver')
    expect(screen.getByTestId('bw-game-over')).toHaveTextContent('you wins with 3 adjacent posts.')
    expect(screen.queryByTestId('bw-actions')).not.toBeInTheDocument()
  })

  it('shows a stalemate draw and a forfeit', () => {
    const { unmount } = renderState('gameOver', s => ({
      ...s,
      winner_id: '',
      win_reason: 'stalemate',
    }))
    expect(screen.getByTestId('bw-game-over')).toHaveTextContent('Stalemate: the game is a draw.')
    unmount()
    renderState('gameOver', s => ({ ...s, winner_id: ME, win_reason: 'forfeit' }))
    expect(screen.getByTestId('bw-game-over')).toHaveTextContent('marshal forfeited. you wins.')
  })

  it('does not accept input on the opponent turn', () => {
    const { onMove } = renderState('opponentTurn')
    expect(screen.getByTestId('bw-hint')).toHaveTextContent('Waiting for marshal.')
    // Cards stay focusable for reordering, but say they cannot be played.
    const cards = hand()
      .getAllByRole('button')
      .filter(b => b.getAttribute('data-testid') !== 'hand-sort-trigger')
    expect(cards.length).toBeGreaterThan(0)
    for (const c of cards) expect(c).toHaveAttribute('aria-disabled', 'true')
    fireEvent.click(cards[0])
    expect(screen.queryByTestId('bw-cancel')).not.toBeInTheDocument()
    expect(screen.queryAllByTestId(/^bw-claim-/)).toHaveLength(0)
    expect(onMove).not.toHaveBeenCalled()
  })

  it('renders spectators without a local hand or actions', () => {
    renderState('spectator')
    expect(screen.queryByTestId('card-hand')).not.toBeInTheDocument()
    expect(screen.queryByTestId('bw-actions')).not.toBeInTheDocument()
    expect(screen.getByTestId('bw-post-2')).toHaveAttribute(
      'aria-label',
      expect.stringContaining("you's side: Crimson 9"),
    )
  })

  it('re-enables input when the server rejects a move', async () => {
    const user = userEvent.setup()
    const onMove = vi.fn(() => Promise.resolve(false))
    renderState('drawPhase', s => s, onMove)
    await act(async () => {
      await user.click(screen.getByTestId('bw-draw-troop'))
    })
    expect(screen.getByTestId('bw-draw-troop')).not.toBeDisabled()
  })

  describe('move hints', () => {
    afterEach(() => useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } }))

    function hintsOn() {
      useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, show_move_hints: true } })
    }

    it('marks nothing while the setting is off', () => {
      renderState('mid')
      expect(document.querySelector('[data-hint]')).toBeNull()
    })

    it('marks playable hand cards and names them a legal play', () => {
      hintsOn()
      renderState('mid')
      const slot = hand().getByRole('button', { name: /Crimson 6/ })
      expect(slot).toHaveAccessibleName(expect.stringContaining('Legal play'))
      expect(slot.closest('[data-card-pose]')).toHaveAttribute('data-hint')
    })

    it('outlines and badges every target of the selected card', async () => {
      hintsOn()
      const user = userEvent.setup()
      renderState('mid')
      await user.click(hand().getByRole('button', { name: /Crimson 6/ }))
      const target = screen.getByRole('button', { name: /^Place Crimson 6 on post 5\./ })
      expect(target.className).toMatch(/hintTarget/)
      expect(target.querySelector('[data-kind="legal"]')).not.toBeNull()
    })

    it('badges a claimable post', () => {
      hintsOn()
      renderState('claimable')
      expect(screen.getByTestId('bw-claim-2').querySelector('[data-kind="legal"]')).not.toBeNull()
    })

    it('marks nothing on the opponent turn', () => {
      hintsOn()
      const f = borderwatchFixture('mid')
      render(
        <Borderwatch
          state={f.state}
          currentPlayerId={BOT}
          localPlayerId={ME}
          onMove={vi.fn()}
          disabled={true}
          isOver={false}
          players={f.players}
        />,
      )
      expect(document.querySelector('[data-hint]')).toBeNull()
    })
  })

  describe('sorting the hand', () => {
    afterEach(() => useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } }))

    const cardNames = () =>
      hand()
        .getAllByRole('button')
        .filter(b => !b.getAttribute('data-testid')?.startsWith('hand-sort'))
        .map(
          b =>
            b.textContent?.match(/(Crimson|Sapphire|Emerald|Amber|Purple|Slate) \d|Defector/)?.[0],
        )

    it('sorts by value from the menu and remembers it for Borderwatch', async () => {
      const user = userEvent.setup()
      renderState('mid')
      await user.click(screen.getByTestId('hand-sort-trigger'))
      await user.click(screen.getByRole('menuitem', { name: 'By value' }))
      expect(cardNames()).toEqual([
        'Amber 3',
        'Emerald 5',
        'Slate 5',
        'Crimson 6',
        'Sapphire 6',
        'Purple 8',
        'Defector',
      ])
      expect(useSettingsStore.getState().settings.hand_sort).toEqual({ borderwatch: 'value' })
    })

    it('keeps the selection on the card when the hand is reordered', async () => {
      const user = userEvent.setup()
      renderState('mid')
      const crimson = hand().getByRole('button', { name: 'Crimson 6' })
      await user.click(crimson)
      expect(screen.getByTestId('bw-hint')).toHaveTextContent('Crimson 6')
      crimson.focus()
      await user.keyboard('{Alt>}{ArrowRight}{/Alt}')
      expect(cardNames().slice(0, 2)).toEqual(['Sapphire 6', 'Crimson 6'])
      expect(hand().getByRole('button', { name: 'Crimson 6' })).toHaveAttribute(
        'aria-pressed',
        'true',
      )
      expect(screen.getByTestId('bw-hint')).toHaveTextContent('Crimson 6')
      // The player's own order is per table: the stored sort is untouched.
      expect(useSettingsStore.getState().settings.hand_sort).toEqual({})
    })
  })

  describe('capturing a post', () => {
    afterEach(() => {
      vi.useRealTimers()
      useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } })
    })

    function captureSetup() {
      const f = borderwatchFixture('claimable')
      const view = (state: BorderwatchState) => (
        <Borderwatch
          state={state}
          currentPlayerId={f.currentPlayerId}
          localPlayerId={f.localPlayerId}
          onMove={vi.fn(() => Promise.resolve(true))}
          disabled={f.disabled}
          isOver={f.isOver}
          players={f.players}
        />
      )
      const utils = render(view(f.state))
      const contested = f.state.posts.flatMap((p, i) => (p.owner === '' ? [i] : []))
      const secure = (owners: Record<number, string>, la: BorderwatchState['last_action']) =>
        utils.rerender(
          view({
            ...f.state,
            posts: f.state.posts.map((p, i) =>
              owners[i] ? { ...p, owner: owners[i], claimable_by: '' } : p,
            ),
            last_action: la,
          }),
        )
      const drawing = (i: number) =>
        screen.getByTestId(`bw-post-${i}`).querySelector('svg[data-control]')
      return { contested, secure, drawing }
    }

    it('plays a claim on the watchtower and leaves its announcement to the action line', () => {
      const { secure, drawing } = captureSetup()
      expect(drawing(2)).not.toHaveAttribute('data-capture')
      secure({ 2: ME }, { player_id: ME, action: 'claim', post: 2 })
      expect(drawing(2)).toHaveAttribute('data-capture', 'playing')
      // The action line names the claim once; nothing is added for it.
      expect(screen.getByTestId('bw-announce')).toHaveTextContent(/^you secured post 3\.$/)
    })

    it('plays posts secured together in order and announces each politely', () => {
      vi.useFakeTimers()
      const { contested, secure, drawing } = captureSetup()
      const [a, b] = contested.filter(i => i !== 2)
      secure({ [a]: BOT, [b]: ME }, { player_id: BOT, action: 'pass' })
      expect(drawing(a)).toHaveAttribute('data-capture', 'playing')
      expect(drawing(b)).toHaveAttribute('data-capture', 'pending')
      const live = screen.getByTestId('bw-announce')
      expect(live).toHaveAttribute('aria-live', 'polite')
      expect(live).toHaveTextContent(
        `marshal passed. Post ${a + 1} secured by marshal. Post ${b + 1} secured by you.`,
      )
      act(() => vi.advanceTimersByTime(900))
      expect(drawing(a)).not.toHaveAttribute('data-capture')
      expect(drawing(b)).toHaveAttribute('data-capture', 'playing')
      act(() => vi.advanceTimersByTime(900))
      expect(drawing(b)).not.toHaveAttribute('data-capture')
    })

    it.each([
      ['reduced motion', { reduce_motion: true }],
      ['speed none', { animation_speed: 'none' as const }],
    ])('shows the final state at once with %s, still announcing', (_, prefs) => {
      useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, ...prefs } })
      const { contested, secure, drawing } = captureSetup()
      const [a] = contested.filter(i => i !== 2)
      secure({ [a]: BOT }, { player_id: BOT, action: 'pass' })
      expect(drawing(a)).not.toHaveAttribute('data-capture')
      expect(drawing(a)).toHaveAttribute('data-control', 'opp')
      expect(screen.getByTestId('bw-announce')).toHaveTextContent(
        `Post ${a + 1} secured by marshal.`,
      )
    })
  })
})

describe('Borderwatch keyboard shortcuts', () => {
  afterEach(() => HotkeyManager.resetInstance())

  it('claims the claimable post with K', async () => {
    const user = userEvent.setup()
    const { onMove } = renderState('claimable')
    await user.keyboard('k')
    expect(onMove).toHaveBeenCalledWith({ action: 'claim', post: 2 })
  })

  it('does not claim with K when nothing can be claimed', async () => {
    const user = userEvent.setup()
    const { onMove } = renderState('mid')
    await user.keyboard('k')
    expect(onMove).not.toHaveBeenCalled()
  })

  it('draws with D and O in the draw phase', async () => {
    const user = userEvent.setup()
    const first = renderState('drawPhase')
    await user.keyboard('o')
    expect(first.onMove).toHaveBeenCalledWith({ action: 'draw', deck: 'order' })
    first.unmount()
    const next = renderState('drawPhase')
    await user.keyboard('d')
    expect(next.onMove).toHaveBeenCalledWith({ action: 'draw', deck: 'troop' })
  })

  it('passes with P only when no card can be played', async () => {
    const user = userEvent.setup()
    const playable = renderState('mid')
    await user.keyboard('p')
    expect(playable.onMove).not.toHaveBeenCalled()
    playable.unmount()
    const stuck = renderState('mid', s =>
      fillMySides({ ...s, hands: { [ME]: ['CRIMSON_6', 'ORD_DEFECTOR'], [BOT]: [] } }),
    )
    await user.keyboard('p')
    expect(stuck.onMove).toHaveBeenCalledWith({ action: 'pass' })
  })

  it('picks a hand card by number and confirms a Scout Report with Enter', async () => {
    const user = userEvent.setup()
    const { onMove, fixture } = renderState('ordersTargeting')
    const position = (fixture.state.hands[ME] ?? []).indexOf('ORD_SCOUT') + 1
    expect(position).toBeGreaterThan(0)
    await user.keyboard(String(position))
    expect(screen.getByTestId('bw-play-scout')).toBeInTheDocument()
    await user.keyboard('{Enter}')
    expect(onMove).toHaveBeenCalledWith({ action: 'play', card: 'ORD_SCOUT' })
  })

  it('does not act on the opponent turn', async () => {
    const user = userEvent.setup()
    const f = borderwatchFixture('claimable')
    const onMove = vi.fn(() => Promise.resolve(true))
    render(
      <Borderwatch
        state={f.state}
        currentPlayerId={BOT}
        localPlayerId={ME}
        onMove={onMove}
        disabled={false}
        isOver={false}
        players={f.players}
      />,
    )
    await user.keyboard('k1')
    expect(onMove).not.toHaveBeenCalled()
  })

  it('does not act while a dialog is open over the game', async () => {
    const user = userEvent.setup()
    const { onMove } = renderState('claimable')
    const dialog = document.createElement('div')
    dialog.setAttribute('role', 'dialog')
    dialog.setAttribute('aria-modal', 'true')
    document.body.appendChild(dialog)
    try {
      await user.keyboard('k')
      expect(onMove).not.toHaveBeenCalled()
    } finally {
      dialog.remove()
    }
  })
})
