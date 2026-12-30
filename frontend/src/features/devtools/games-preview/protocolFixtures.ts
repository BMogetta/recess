import type { TeamResult } from '@/features/game/team-result'
import type { ContainmentProtocolState } from '@/games/registry'
import { LOCAL_ID, type PreviewFixture, type PreviewPlayer, SPECTATOR_ID } from './fixtures'

// ---------------------------------------------------------------------------
// Containment Protocol fixtures: filtered views as the server sends them to
// the local player (their own cards blank, the deck order hidden).
// ---------------------------------------------------------------------------

const ADA = 'p-ada'
const BOT = 'p-bot'
const LIN = 'p-lin'

type Hand = ContainmentProtocolState['hands'][string]
type Card = Hand[number]
type Knowledge = Card['knowledge']

const COLORS: ContainmentProtocolState['colors'] = ['RED', 'BLUE', 'GREEN', 'YELLOW', 'WHITE']

// A function, not a constant: fixtures.ts imports this module, so its
// exports are not initialised yet while this module evaluates.
function previewPlayers(): PreviewPlayer[] {
  return [
    { id: LOCAL_ID, username: 'you' },
    { id: ADA, username: 'ada' },
    { id: BOT, username: 'relay', is_bot: true, bot_profile: 'medium' },
    { id: LIN, username: 'lin' },
  ]
}

/**
 * The local player's real cards, which the server never sends. The preview
 * reducer reveals them when the local player plays or discards.
 */
const SECRET: Record<number, { color: string; value: number }> = {
  0: { color: 'RED', value: 1 },
  1: { color: 'BLUE', value: 4 },
  2: { color: 'GREEN', value: 2 },
  3: { color: 'WHITE', value: 5 },
}

function fresh(): Knowledge {
  return {
    colors: [...COLORS],
    values: [1, 2, 3, 4, 5],
    color_clues: [],
    value_clue: 0,
    touched: false,
  }
}

function card(id: number, code: string, k: Partial<Knowledge> = {}): Card {
  const colors: Record<string, string> = {
    R: 'RED',
    B: 'BLUE',
    G: 'GREEN',
    Y: 'YELLOW',
    W: 'WHITE',
  }
  return {
    id,
    color: code ? colors[code[0]] : '',
    value: code ? Number(code[1]) : 0,
    knowledge: { ...fresh(), ...k },
  }
}

function hidden(id: number, k: Partial<Knowledge> = {}): Card {
  return card(id, '', k)
}

function base(): ContainmentProtocolState {
  return {
    players: [LOCAL_ID, ADA, BOT, LIN],
    variant: 'base',
    colors: [...COLORS],
    hands: {
      [LOCAL_ID]: [hidden(0), hidden(1), hidden(2), hidden(3)],
      [ADA]: [card(4, 'Y1'), card(5, 'B2'), card(6, 'R3'), card(7, 'G1')],
      [BOT]: [card(8, 'W1'), card(9, 'Y4'), card(10, 'B1'), card(11, 'R2')],
      [LIN]: [card(12, 'G3'), card(13, 'W2'), card(14, 'Y2'), card(15, 'B5')],
    },
    deck: [],
    deck_count: 34,
    stacks: { RED: 0, BLUE: 0, GREEN: 0, YELLOW: 0, WHITE: 0 },
    discard: [],
    clues: 8,
    max_clues: 8,
    faults: 0,
    max_faults: 3,
    turn: 0,
    final_round: false,
    final_turns_left: 0,
    phase: 'playing',
    outcome: '',
    end_reason: '',
    score: 0,
    max_score: 25,
    clue_log: [],
    last_action: null,
  }
}

/** Mid game with clues on several hands, including the local one. */
function withClues(): ContainmentProtocolState {
  const s = base()
  s.turn = 14
  s.stacks = { RED: 2, BLUE: 1, GREEN: 1, YELLOW: 0, WHITE: 1 }
  s.score = 5
  s.clues = 3
  s.faults = 1
  s.deck_count = 21
  s.discard = [
    { id: 30, color: 'YELLOW', value: 1 },
    { id: 31, color: 'RED', value: 4 },
    { id: 32, color: 'BLUE', value: 1 },
    { id: 33, color: 'WHITE', value: 3 },
  ]
  s.hands[LOCAL_ID] = [
    hidden(0, { colors: ['RED'], color_clues: ['RED'], values: [1, 2, 3, 4, 5], touched: true }),
    hidden(1, { colors: ['BLUE', 'GREEN', 'YELLOW', 'WHITE'], values: [1, 2, 3, 5] }),
    hidden(2, {
      values: [3],
      value_clue: 3,
      touched: true,
      colors: ['BLUE', 'GREEN', 'YELLOW', 'WHITE'],
    }),
    hidden(3, { colors: ['BLUE', 'GREEN', 'YELLOW', 'WHITE'], values: [1, 2, 4, 5] }),
  ]
  s.hands[ADA] = [
    card(4, 'Y1', { values: [1], value_clue: 1, touched: true }),
    card(5, 'B2', { colors: ['BLUE'], color_clues: ['BLUE'], touched: true }),
    card(6, 'R5'),
    card(16, 'G4'),
  ]
  s.hands[BOT] = [
    card(8, 'W2'),
    card(9, 'Y4'),
    card(17, 'G2', { values: [2], value_clue: 2, touched: true }),
    card(18, 'R3'),
  ]
  s.hands[LIN] = [
    card(12, 'G3'),
    card(13, 'W4'),
    card(19, 'Y2'),
    card(15, 'B5', { values: [5], value_clue: 5, touched: true }),
  ]
  s.last_action = {
    player_id: LIN,
    action: 'clue',
    target: LOCAL_ID,
    color: 'RED',
    touched: [0],
    success: false,
    fault: false,
    bonus_clue: false,
    drew: false,
  }
  return s
}

function finalRound(): ContainmentProtocolState {
  const s = withClues()
  s.turn = 41
  s.deck_count = 0
  s.final_round = true
  s.final_turns_left = 3
  s.stacks = { RED: 4, BLUE: 3, GREEN: 3, YELLOW: 2, WHITE: 4 }
  s.score = 16
  s.clues = 5
  s.last_action = {
    player_id: LIN,
    action: 'play',
    card: { id: 40, color: 'YELLOW', value: 2 },
    success: true,
    fault: false,
    bonus_clue: false,
    drew: true,
  }
  return s
}

function revealLocal(s: ContainmentProtocolState): ContainmentProtocolState {
  s.hands[LOCAL_ID] = s.hands[LOCAL_ID].map(c => ({
    ...c,
    ...(SECRET[c.id] ?? { color: 'GREEN', value: 4 }),
  }))
  return s
}

/** A non-seated viewer sees no card identity while the game runs. */
function hideAll(s: ContainmentProtocolState): ContainmentProtocolState {
  for (const id of Object.keys(s.hands)) {
    s.hands[id] = s.hands[id].map(c => ({ ...c, color: '', value: 0 }))
  }
  return s
}

function victory(): ContainmentProtocolState {
  const s = revealLocal(finalRound())
  s.final_round = false
  s.final_turns_left = 0
  s.phase = 'game_over'
  s.outcome = 'victory'
  s.end_reason = 'all_stacks_complete'
  s.stacks = { RED: 5, BLUE: 5, GREEN: 5, YELLOW: 5, WHITE: 5 }
  s.score = 25
  s.deck_count = 6
  s.last_action = {
    player_id: LOCAL_ID,
    action: 'play',
    card: { id: 3, color: 'WHITE', value: 5 },
    success: true,
    fault: false,
    bonus_clue: true,
    drew: true,
  }
  return s
}

function defeat(): ContainmentProtocolState {
  const s = revealLocal(withClues())
  s.phase = 'game_over'
  s.outcome = 'defeat'
  s.end_reason = 'third_fault'
  s.faults = 3
  s.score = 0
  s.discard = [
    ...s.discard,
    { id: 41, color: 'BLUE', value: 4 },
    { id: 42, color: 'GREEN', value: 3 },
  ]
  s.last_action = {
    player_id: ADA,
    action: 'play',
    card: { id: 42, color: 'GREEN', value: 3 },
    success: false,
    fault: true,
    bonus_clue: false,
    drew: true,
  }
  return s
}

type Scenario = 'start' | 'mid' | 'finalRound' | 'victory' | 'defeat' | 'spectator' | string

/** Containment Protocol fixture for a preview scenario. */
export function protocolFixture(scenario: Scenario): PreviewFixture<ContainmentProtocolState> & {
  team?: TeamResult
} {
  const common = {
    currentPlayerId: LOCAL_ID,
    localPlayerId: LOCAL_ID,
    players: previewPlayers(),
    disabled: false,
    isOver: false,
    winnerId: null,
    isSpectator: false,
  }
  switch (scenario) {
    case 'start':
      return { ...common, state: base() }
    case 'finalRound':
      return { ...common, state: finalRound() }
    case 'victory': {
      const state = victory()
      return {
        ...common,
        state,
        disabled: true,
        isOver: true,
        team: { outcome: 'victory', score: 25, max_score: 25 },
      }
    }
    case 'defeat':
      return {
        ...common,
        state: defeat(),
        currentPlayerId: ADA,
        disabled: true,
        isOver: true,
        team: { outcome: 'defeat', score: 0, max_score: 25 },
      }
    case 'spectator':
      return {
        ...common,
        state: hideAll(withClues()),
        currentPlayerId: BOT,
        localPlayerId: SPECTATOR_ID,
        disabled: true,
        isSpectator: true,
      }
    default:
      return { ...common, state: withClues() }
  }
}

/**
 * Minimal local "server" for the preview: applies the local player's clue,
 * play or discard so the board reacts. It is not a rules engine.
 */
export function applyProtocolMove(
  s: ContainmentProtocolState,
  playerId: string,
  payload: Record<string, unknown>,
): ContainmentProtocolState {
  const next: ContainmentProtocolState = structuredClone(s)
  next.turn += 1
  if (payload.action === 'clue') {
    const target = String(payload.target)
    const color = typeof payload.color === 'string' ? payload.color : ''
    const value = typeof payload.value === 'number' ? payload.value : 0
    const touched: number[] = []
    next.hands[target] = next.hands[target].map(c => {
      const match = color ? c.color === color : c.value === value
      const k = { ...c.knowledge }
      if (match) {
        touched.push(c.id)
        k.touched = true
        if (color) {
          k.colors = [color]
          k.color_clues = [...k.color_clues, color]
        } else {
          k.values = [value]
          k.value_clue = value
        }
      } else if (color) k.colors = k.colors.filter(x => x !== color)
      else k.values = k.values.filter(x => x !== value)
      return { ...c, knowledge: k }
    })
    next.clues -= 1
    next.last_action = {
      player_id: playerId,
      action: 'clue',
      target,
      color,
      value,
      touched,
      success: false,
      fault: false,
      bonus_clue: false,
      drew: false,
    }
    return next
  }
  const id = Number(payload.card_id)
  const hand = next.hands[playerId]
  const idx = hand.findIndex(c => c.id === id)
  if (idx < 0) return s
  const face = SECRET[id] ?? { color: 'GREEN', value: 4 }
  const played = { id, ...face }
  hand.splice(idx, 1)
  hand.push(hidden(100 + next.turn))
  next.deck_count = Math.max(0, next.deck_count - 1)
  let success = false
  let fault = false
  if (payload.action === 'play' && next.stacks[face.color] === face.value - 1) {
    next.stacks[face.color] = face.value
    next.score += 1
    success = true
  } else {
    next.discard.push(played)
    if (payload.action === 'play') {
      next.faults += 1
      fault = true
    } else next.clues = Math.min(next.max_clues, next.clues + 1)
  }
  next.last_action = {
    player_id: playerId,
    action: payload.action === 'play' ? 'play' : 'discard',
    card: played,
    success,
    fault,
    bonus_clue: false,
    drew: true,
  }
  return next
}
