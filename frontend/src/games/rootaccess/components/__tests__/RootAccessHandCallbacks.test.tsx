import { act, render } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import type { CardName } from '../CardDisplay'
import { RootAccess, type RootAccessState } from '../RootAccess'

// The hand is replaced by a stub that keeps its props, so a test can call
// what the real hand calls on a drop on the pile or a selection, including
// for a card the real hand would never let the player activate.
interface HandProps {
  cards: CardName[]
  ids: string[]
  onSelect: (card: CardName, id: string) => void
  onPlay?: (card: CardName, id: string) => unknown
}
const hand = vi.hoisted(() => ({ props: null as HandProps | null }))
vi.mock('../HandDisplay', () => ({
  HandDisplay: (props: HandProps) => {
    hand.props = props
    return null
  },
}))

vi.mock('@/lib/sfx/engine', () => ({
  sfx: { play: vi.fn(), preload: vi.fn() },
}))
vi.mock('@/stores/roomStore', () => ({
  useRoomStore: (selector: (s: unknown) => unknown) => selector({ presenceMap: {} }),
}))
vi.mock('@/features/game/top-bar-slot', () => ({
  useGameTopBarSlot: () => null,
}))

const LOCAL = 'local-1'
const OPP = 'opp-1'
const LIN = 'lin-1'

function state(hand: CardName[], extra: Partial<RootAccessState> = {}): RootAccessState {
  return {
    round: 1,
    phase: 'playing',
    players: [LOCAL, OPP],
    tokens: { [LOCAL]: 0, [OPP]: 0 },
    eliminated: [],
    protected: [],
    backdoor_played_by: [],
    discard_piles: { [LOCAL]: [], [OPP]: [] },
    set_aside_visible: [],
    deck: ['ping', 'ping'],
    hands: { [LOCAL]: hand, [OPP]: [] },
    round_winner_id: null,
    game_winner_id: null,
    ...extra,
  }
}

function renderGame(s: RootAccessState) {
  const onMove = vi.fn()
  render(
    <RootAccess
      state={s}
      currentPlayerId={LOCAL}
      localPlayerId={LOCAL}
      onMove={onMove}
      disabled={false}
      isOver={false}
      players={s.players.map(id => ({ id, username: id }))}
    />,
  )
  return onMove
}

function idOf(card: CardName): string {
  const p = hand.props
  if (!p) throw new Error('hand not rendered')
  return p.ids[p.cards.indexOf(card)]
}

/** What the hand does when a card is dropped on the pile. */
function drop(card: CardName): unknown {
  let result: unknown
  act(() => {
    result = hand.props?.onPlay?.(card, idOf(card))
  })
  return result
}

function select(card: CardName) {
  act(() => hand.props?.onSelect(card, idOf(card)))
}

describe('RootAccess - hand callbacks with play without confirmation', () => {
  beforeEach(() => {
    hand.props = null
    useSettingsStore.setState({
      settings: {
        ...DEFAULT_SETTINGS,
        game_settings: { rootaccess: { play_without_confirmation: true } },
      },
    })
  })
  afterEach(() => useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } }))

  it('tells the hand a drop was played when the selection sent it', () => {
    const onMove = renderGame(state(['swap', 'firewall']))
    expect(drop('swap')).toBe(true)
    expect(onMove).toHaveBeenCalledOnce()
    expect(onMove).toHaveBeenCalledWith({ card: 'swap', target_player_id: OPP })
  })

  it('springs a dropped targeted card back while a seat still has to be picked', () => {
    const onMove = renderGame(
      state(['sniffer', 'firewall'], {
        players: [LOCAL, OPP, LIN],
        tokens: { [LOCAL]: 0, [OPP]: 0, [LIN]: 0 },
        discard_piles: { [LOCAL]: [], [OPP]: [], [LIN]: [] },
        hands: { [LOCAL]: ['sniffer', 'firewall'], [OPP]: [], [LIN]: [] },
      }),
    )
    expect(drop('sniffer')).toBe(false)
    expect(onMove).not.toHaveBeenCalled()
  })

  it('plays a dropped card that needs no target', () => {
    const onMove = renderGame(state(['firewall', 'swap']))
    expect(drop('firewall')).toBe(true)
    expect(onMove).toHaveBeenCalledWith({ card: 'firewall' })
  })

  it('never sends a blocked card, selected or dropped', () => {
    const onMove = renderGame(state(['swap', 'encrypted_key']))
    select('swap')
    expect(drop('swap')).toBe(false)
    expect(onMove).not.toHaveBeenCalled()
  })
})
