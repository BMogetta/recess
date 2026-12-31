import type { ForgedProvenanceState } from '@/games/registry'
import type { SimultaneousPhase } from '@/lib/schema-generated.zod'
import { LOCAL_ID, type PreviewFixture, type PreviewPlayer, SPECTATOR_ID } from './fixtures'

// ---------------------------------------------------------------------------
// Forged Provenance fixtures: filtered views as the server sends them to the
// local player (rival hands and stacks empty, counts kept).
// ---------------------------------------------------------------------------

const ADA = 'p-ada'
const BOT = 'p-bot'
const LIN = 'p-lin'
const MOE = 'p-moe'
const KAI = 'p-kai'

type Tile = 'relic' | 'forgery'
type Identity = ForgedProvenanceState['identities'][string]

const IDENTITY_ORDER: Identity[] = [
  'archivist',
  'restorer',
  'broker',
  'smuggler',
  'curator',
  'patron',
]

// Functions, not constants: fixtures.ts imports this module, so its exports
// are not initialised yet while this module evaluates.
function previewPlayers(): PreviewPlayer[] {
  return [
    { id: LOCAL_ID, username: 'you' },
    { id: ADA, username: 'ada' },
    { id: BOT, username: 'appraiser', is_bot: true, bot_profile: 'medium' },
    { id: LIN, username: 'lin' },
    { id: MOE, username: 'moe' },
    { id: KAI, username: 'kai' },
  ]
}

function seats(n: number): string[] {
  return [LOCAL_ID, ADA, BOT, LIN, MOE, KAI].slice(0, n)
}

function counts(ids: string[], value: number): Record<string, number> {
  return Object.fromEntries(ids.map(p => [p, value]))
}

/** A fresh round: every dealer with their four crates in hand. */
function base(n: number): ForgedProvenanceState {
  const ids = seats(n)
  const empty = () => Object.fromEntries(ids.map(p => [p, [] as Tile[]]))
  return {
    players: ids,
    identities: Object.fromEntries(ids.map((p, i) => [p, IDENTITY_ORDER[i]])),
    eliminated: [],
    withdrawn: [],
    phase: 'opening',
    round: 1,
    starter: LOCAL_ID,
    hands: { ...empty(), [LOCAL_ID]: ['relic', 'relic', 'relic', 'forgery'] },
    stacks: empty(),
    hand_counts: counts(ids, 4),
    stack_counts: counts(ids, 0),
    tile_counts: counts(ids, 4),
    seals: counts(ids, 0),
    placed: [],
    bid: 0,
    bidder: '',
    passed: [],
    bids: [],
    appraiser: '',
    reveals: [],
    last_appraisal: null,
    winner_id: '',
    end_reason: '',
  }
}

/** Placement in round 3 at a table of six: stacks of different heights. */
function placement(): ForgedProvenanceState {
  const s = base(6)
  s.round = 3
  s.starter = ADA
  s.phase = 'placement'
  s.hands[LOCAL_ID] = ['relic', 'forgery']
  s.stacks[LOCAL_ID] = ['relic', 'relic']
  Object.assign(s.hand_counts, { [LOCAL_ID]: 2, [ADA]: 1, [BOT]: 2, [LIN]: 3, [MOE]: 1, [KAI]: 0 })
  Object.assign(s.stack_counts, { [LOCAL_ID]: 2, [ADA]: 2, [BOT]: 1, [LIN]: 1, [MOE]: 2, [KAI]: 1 })
  Object.assign(s.tile_counts, { [LOCAL_ID]: 4, [ADA]: 3, [BOT]: 3, [LIN]: 4, [MOE]: 3, [KAI]: 1 })
  Object.assign(s.seals, { [ADA]: 1, [MOE]: 1 })
  s.eliminated = []
  s.last_appraisal = {
    round: 2,
    appraiser: KAI,
    bid: 4,
    reveals: [
      { owner: KAI, tile: 'relic' },
      { owner: MOE, tile: 'forgery' },
    ],
    success: false,
    forgery_owner: MOE,
    lost: true,
    lost_tile: '',
    eliminated: false,
  }
  return s
}

/** Bidding at a table of four: ada opened at 2, the local dealer to raise. */
function bidding(): ForgedProvenanceState {
  const s = base(4)
  s.round = 2
  s.starter = ADA
  s.phase = 'bidding'
  s.hands[LOCAL_ID] = ['relic', 'forgery']
  s.stacks[LOCAL_ID] = ['relic', 'relic']
  Object.assign(s.hand_counts, { [LOCAL_ID]: 2, [ADA]: 2, [BOT]: 3, [LIN]: 2 })
  Object.assign(s.stack_counts, { [LOCAL_ID]: 2, [ADA]: 2, [BOT]: 1, [LIN]: 1 })
  Object.assign(s.tile_counts, { [LOCAL_ID]: 4, [ADA]: 4, [BOT]: 4, [LIN]: 3 })
  Object.assign(s.seals, { [BOT]: 1 })
  s.bid = 2
  s.bidder = ADA
  s.bids = [
    { player: ADA, amount: 2 },
    { player: BOT, amount: 0 },
    { player: LIN, amount: 0 },
  ]
  s.passed = [BOT, LIN]
  return s
}

/** The bot appraises 4: its own crate and ada's top crate are relics. */
function appraisal(): ForgedProvenanceState {
  const s = bidding()
  s.phase = 'appraisal'
  s.bid = 4
  s.bidder = BOT
  s.appraiser = BOT
  s.bids = [...s.bids.slice(0, 1), { player: BOT, amount: 4 }]
  s.passed = [LIN, LOCAL_ID, ADA]
  s.reveals = [
    { owner: BOT, tile: 'relic' },
    { owner: ADA, tile: 'relic' },
  ]
  s.stack_counts[BOT] = 0
  s.stack_counts[ADA] = 1
  return s
}

function finished(): ForgedProvenanceState {
  const s = base(4)
  s.round = 7
  s.phase = 'over'
  s.starter = LOCAL_ID
  s.hands[LOCAL_ID] = ['relic', 'relic', 'forgery']
  Object.assign(s.hand_counts, { [LOCAL_ID]: 3, [ADA]: 0, [BOT]: 2, [LIN]: 4 })
  Object.assign(s.tile_counts, { [LOCAL_ID]: 3, [ADA]: 0, [BOT]: 2, [LIN]: 4 })
  Object.assign(s.seals, { [LOCAL_ID]: 2, [LIN]: 1 })
  s.eliminated = [ADA]
  s.winner_id = LOCAL_ID
  s.end_reason = 'seals'
  s.last_appraisal = {
    round: 7,
    appraiser: LOCAL_ID,
    bid: 3,
    reveals: [
      { owner: LOCAL_ID, tile: 'relic' },
      { owner: LIN, tile: 'relic' },
      { owner: BOT, tile: 'relic' },
    ],
    success: true,
    forgery_owner: '',
    lost: false,
    lost_tile: '',
    eliminated: false,
  }
  return s
}

function openingPhase(ids: string[], committed: string[]): SimultaneousPhase {
  return {
    phase_id: 0,
    players: ids,
    committed,
    pending: ids.filter(p => !committed.includes(p)),
  }
}

type Scenario = 'start' | 'mid' | 'myTurn' | 'opponentTurn' | 'gameOver' | 'spectator'

/** Fixture state for one preview scenario. */
export function forgedProvenanceFixture(
  scenario: Scenario | string,
): PreviewFixture<ForgedProvenanceState> {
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
        currentPlayerId: '',
        state: base(4),
        phase: openingPhase(seats(4), [ADA, BOT]),
      }
    case 'myTurn':
      return { ...common, state: bidding() }
    case 'opponentTurn':
      return { ...common, state: appraisal(), currentPlayerId: BOT, disabled: true }
    case 'gameOver':
      return {
        ...common,
        state: finished(),
        currentPlayerId: LOCAL_ID,
        disabled: true,
        isOver: true,
        winnerId: LOCAL_ID,
      }
    case 'spectator': {
      const state = appraisal()
      state.hands[LOCAL_ID] = []
      state.stacks[LOCAL_ID] = []
      return {
        ...common,
        state,
        currentPlayerId: BOT,
        localPlayerId: SPECTATOR_ID,
        disabled: true,
        isSpectator: true,
      }
    }
    default:
      return { ...common, state: placement() }
  }
}

/**
 * Local "fake server" for the preview: applies the local dealer's move so
 * the table reacts. It is not the engine: the rules live in game-server.
 */
export function applyForgedProvenanceMove(
  fixture: PreviewFixture<ForgedProvenanceState>,
  payload: Record<string, unknown>,
): PreviewFixture<ForgedProvenanceState> {
  const me = fixture.localPlayerId
  const s: ForgedProvenanceState = structuredClone(fixture.state)
  const tile = payload.tile === 'forgery' ? 'forgery' : 'relic'
  const take = () => {
    const at = s.hands[me].indexOf(tile)
    if (at >= 0) s.hands[me].splice(at, 1)
    s.stacks[me] = [...s.stacks[me], tile]
    s.hand_counts[me] = s.hands[me].length
    s.stack_counts[me] = s.stacks[me].length
  }
  switch (payload.action) {
    case 'place': {
      take()
      const phase = fixture.phase
      return {
        ...fixture,
        state: s,
        phase: phase
          ? {
              ...phase,
              committed: [...phase.committed, me],
              pending: phase.pending.filter(p => p !== me),
              own_move: payload,
            }
          : phase,
      }
    }
    case 'add':
      take()
      return { ...fixture, state: s, currentPlayerId: ADA, disabled: true }
    case 'bid': {
      const amount = Number(payload.amount)
      s.bid = amount
      s.bidder = me
      s.bids = [...s.bids, { player: me, amount }]
      s.phase = 'bidding'
      return { ...fixture, state: s, currentPlayerId: ADA, disabled: true }
    }
    case 'pass':
      s.passed = [...s.passed, me]
      s.bids = [...s.bids, { player: me, amount: 0 }]
      return { ...fixture, state: s, currentPlayerId: ADA, disabled: true }
  }
  return fixture
}
