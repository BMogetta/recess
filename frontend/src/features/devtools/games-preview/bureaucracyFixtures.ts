import type { BureaucracyState } from '@/games/registry'
import { LOCAL_ID, type PreviewFixture, type PreviewPlayer, SPECTATOR_ID } from './fixtures'

// ---------------------------------------------------------------------------
// Bureaucracy fixtures: filtered views as the server sends them to the local
// player (other hands empty, the card in flight hidden unless seen).
// ---------------------------------------------------------------------------

const ADA = 'p-ada'
const BOT = 'p-bot'
const LIN = 'p-lin'
const MOE = 'p-moe'

type Card = BureaucracyState['trays'][string][number]
type DossierType = Card['type']

const TYPES: DossierType[] = [
  'tax_audit',
  'zoning_citation',
  'noise_complaint',
  'health_violation',
  'subpoena',
  'permit_freeze',
  'bribery_probe',
  'asset_seizure',
]

// A function, not a constant: fixtures.ts imports this module, so its
// exports are not initialised yet while this module evaluates.
function previewPlayers(): PreviewPlayer[] {
  return [
    { id: LOCAL_ID, username: 'you' },
    { id: ADA, username: 'ada' },
    { id: BOT, username: 'clerk', is_bot: true, bot_profile: 'medium' },
    { id: LIN, username: 'lin' },
    { id: MOE, username: 'moe' },
  ]
}

/** The k-th copy of a type, with the server's id (type index * 8 + k). */
function card(type: DossierType, k: number): Card {
  return { id: TYPES.indexOf(type) * 8 + k, type }
}

function cards(...list: [DossierType, number][]): Card[] {
  return list.map(([type, k]) => card(type, k))
}

/** Seat order; a function for the same reason as previewPlayers. */
function seats(): string[] {
  return [LOCAL_ID, ADA, BOT, LIN, MOE]
}

function base(): BureaucracyState {
  const hand = cards(
    ['tax_audit', 0],
    ['tax_audit', 1],
    ['zoning_citation', 0],
    ['noise_complaint', 0],
    ['health_violation', 0],
    ['subpoena', 0],
    ['permit_freeze', 0],
    ['permit_freeze', 1],
    ['bribery_probe', 0],
    ['asset_seizure', 0],
    ['asset_seizure', 1],
    ['asset_seizure', 2],
    ['noise_complaint', 1],
  )
  const empty = Object.fromEntries(seats().map(p => [p, [] as Card[]]))
  return {
    players: seats(),
    withdrawn: [],
    phase: 'offer',
    hands: { ...empty, [LOCAL_ID]: hand },
    hand_counts: { [LOCAL_ID]: 13, [ADA]: 13, [BOT]: 13, [LIN]: 13, [MOE]: 12 },
    trays: { ...empty },
    removed: [],
    removed_count: 0,
    round: null,
    last_round: null,
    rounds_played: 0,
    loser_id: '',
    winner_id: '',
    end_reason: '',
    sanction_type: '',
  }
}

/** Twelve rounds in: trays filling up, Lin one Subpoena away. */
function midGame(): BureaucracyState {
  const s = base()
  s.hands[LOCAL_ID] = s.hands[LOCAL_ID].slice(0, 10)
  s.hand_counts = { [LOCAL_ID]: 10, [ADA]: 11, [BOT]: 9, [LIN]: 10, [MOE]: 10 }
  s.trays = {
    [LOCAL_ID]: cards(['health_violation', 1], ['bribery_probe', 1]),
    [ADA]: cards(['zoning_citation', 1], ['zoning_citation', 2], ['tax_audit', 2]),
    [BOT]: cards(
      ['noise_complaint', 2],
      ['permit_freeze', 2],
      ['asset_seizure', 3],
      ['tax_audit', 3],
    ),
    [LIN]: cards(['subpoena', 1], ['subpoena', 2], ['subpoena', 3], ['health_violation', 2]),
    [MOE]: cards(['bribery_probe', 2]),
  }
  s.rounds_played = 14
  s.last_round = {
    number: 14,
    card: card('subpoena', 3),
    declared: 'permit_freeze',
    sender: ADA,
    judge: LIN,
    verdict: 'true',
    correct: false,
    taker: LIN,
    chain: [{ from: ADA, to: LIN, declared: 'permit_freeze' }],
  }
  return s
}

/** The local player received a card from Ada, passed on by the bot. */
function responding(): BureaucracyState {
  const s = midGame()
  s.phase = 'respond'
  s.hand_counts[ADA] = 10
  s.round = {
    number: 15,
    starter: ADA,
    sender: BOT,
    receiver: LOCAL_ID,
    declared: 'subpoena',
    card: null,
    involved: [ADA, BOT, LOCAL_ID],
    seen_by: [ADA, BOT],
    chain: [
      { from: ADA, to: BOT, declared: 'health_violation' },
      { from: BOT, to: LOCAL_ID, declared: 'subpoena' },
    ],
  }
  return s
}

/** Lin is deciding what to do with a card Moe passed. */
function opponentTurn(): BureaucracyState {
  const s = midGame()
  s.phase = 'pass_on'
  s.hand_counts[MOE] = 9
  s.round = {
    number: 15,
    starter: MOE,
    sender: MOE,
    receiver: LIN,
    declared: 'tax_audit',
    card: null,
    involved: [MOE, LIN],
    seen_by: [MOE, LIN],
    chain: [{ from: MOE, to: LIN, declared: 'tax_audit' }],
  }
  return s
}

/** Lin took a fourth Subpoena. */
function sanctioned(): BureaucracyState {
  const s = midGame()
  s.phase = 'over'
  s.trays[LIN] = [...s.trays[LIN], card('subpoena', 4)]
  s.rounds_played = 15
  s.last_round = {
    number: 15,
    card: card('subpoena', 4),
    declared: 'subpoena',
    sender: LOCAL_ID,
    judge: LIN,
    verdict: 'false',
    correct: false,
    taker: LIN,
    chain: [{ from: LOCAL_ID, to: LIN, declared: 'subpoena' }],
  }
  s.loser_id = LIN
  s.end_reason = 'sanction'
  s.sanction_type = 'subpoena'
  return s
}

/** A fresh 2-player deal: 10 cards out of play unseen. */
function twoPlayers(): BureaucracyState {
  const s = base()
  s.players = [LOCAL_ID, BOT]
  // Three of each type, plus three more: 27 cards each from the 54 dealt.
  const hand = TYPES.flatMap(type => [0, 1, 2].map(k => card(type, k)))
  hand.push(card('tax_audit', 3), card('subpoena', 3), card('asset_seizure', 3))
  s.hands = { [LOCAL_ID]: hand, [BOT]: [] }
  s.hand_counts = { [LOCAL_ID]: 27, [BOT]: 27 }
  s.trays = { [LOCAL_ID]: [], [BOT]: [] }
  s.removed_count = 10
  return s
}

type Scenario = 'start' | 'mid' | 'myTurn' | 'opponentTurn' | 'gameOver' | 'spectator'

/** Fixture state for one preview scenario. */
export function bureaucracyFixture(scenario: Scenario | string): PreviewFixture<BureaucracyState> {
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
      return {
        ...common,
        players: previewPlayers().filter(p => p.id === LOCAL_ID || p.id === BOT),
        state: twoPlayers(),
      }
    case 'myTurn':
      return { ...common, state: midGame() }
    case 'opponentTurn':
      return { ...common, state: opponentTurn(), currentPlayerId: LIN, disabled: true }
    case 'gameOver':
      return { ...common, state: sanctioned(), currentPlayerId: LIN, disabled: true, isOver: true }
    case 'spectator': {
      const state = responding()
      state.hands[LOCAL_ID] = []
      return {
        ...common,
        state,
        localPlayerId: SPECTATOR_ID,
        disabled: true,
        isSpectator: true,
      }
    }
    default:
      return { ...common, state: responding() }
  }
}

/**
 * Local "fake server" for the preview: applies the local player's move so
 * the table animates. A judged card is a Subpoena the preview pretends was
 * in play; the rules are the engine's, not this reducer's.
 */
export function applyBureaucracyMove(
  s: BureaucracyState,
  playerId: string,
  payload: Record<string, unknown>,
): { state: BureaucracyState; currentPlayerId: string } {
  const next: BureaucracyState = structuredClone(s)
  const declared = String(payload.declared ?? '')
  const to = String(payload.to ?? '')
  switch (payload.action) {
    case 'offer': {
      const id = Number(payload.card_id)
      const played = next.hands[playerId].find(c => c.id === id) ?? null
      next.hands[playerId] = next.hands[playerId].filter(c => c.id !== id)
      next.hand_counts[playerId] = next.hands[playerId].length
      next.phase = 'respond'
      next.round = {
        number: next.rounds_played + 1,
        starter: playerId,
        sender: playerId,
        receiver: to,
        declared,
        card: played,
        involved: [playerId, to],
        seen_by: [playerId],
        chain: [{ from: playerId, to, declared }],
      }
      return { state: next, currentPlayerId: to }
    }
    case 'look': {
      if (next.round) {
        next.round.seen_by = [...next.round.seen_by, playerId]
        next.round.card = card('subpoena', 5)
      }
      next.phase = 'pass_on'
      return { state: next, currentPlayerId: playerId }
    }
    case 'pass_on': {
      const r = next.round
      if (r) {
        r.chain = [...r.chain, { from: playerId, to, declared }]
        r.involved = [...r.involved, to]
        r.sender = playerId
        r.receiver = to
        r.declared = declared
      }
      next.phase = 'respond'
      return { state: next, currentPlayerId: to }
    }
    case 'judge': {
      const r = next.round
      if (!r) return { state: next, currentPlayerId: playerId }
      const revealed = r.card ?? card('subpoena', 5)
      const truth = revealed.type === r.declared
      const correct = (payload.verdict === 'true') === truth
      const taker = correct ? r.sender : r.receiver
      next.trays[taker] = [...(next.trays[taker] ?? []), revealed]
      next.last_round = {
        number: r.number,
        card: revealed,
        declared: r.declared,
        sender: r.sender,
        judge: r.receiver,
        verdict: payload.verdict === 'true' ? 'true' : 'false',
        correct,
        taker,
        chain: r.chain,
      }
      next.round = null
      next.rounds_played += 1
      next.phase = 'offer'
      return { state: next, currentPlayerId: taker }
    }
  }
  return { state: next, currentPlayerId: playerId }
}
