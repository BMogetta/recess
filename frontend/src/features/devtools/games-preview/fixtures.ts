import type { RootAccessState, TicTacToeState } from '@/games/registry'
import type { SimultaneousPhase } from '@/lib/schema-generated.zod'
import { borderwatchFixture } from './borderwatchFixtures'
import { bureaucracyFixture } from './bureaucracyFixtures'
import { centralYardFixture } from './centralYardFixtures'
import { forgedProvenanceFixture } from './forgedProvenanceFixtures'
import type { PreviewGame, PreviewScenario } from './options'
import { protocolFixture } from './protocolFixtures'

// ---------------------------------------------------------------------------
// Static fixture states for the dev-only games preview. They mirror the
// filtered views the backend sends to a client, so renderers can be checked
// without a running backend.
// ---------------------------------------------------------------------------

export { PREVIEW_GAMES, PREVIEW_SCENARIOS, type PreviewGame, type PreviewScenario } from './options'

type CommonScenario = Exclude<
  PreviewScenario,
  | 'sellBonus'
  | 'roundEnd'
  | 'stalled'
  | 'fullHand'
  | 'claimable'
  | 'ordersTargeting'
  | 'drawPhase'
  | 'scoutReturn'
  | 'postStates'
  | 'finalRound'
  | 'victory'
  | 'defeat'
>

export const SCENARIO_LABELS: Record<PreviewScenario, string> = {
  start: 'Start',
  mid: 'Mid-game',
  myTurn: 'My turn',
  opponentTurn: 'Opponent turn',
  gameOver: 'Game over',
  spectator: 'Spectator',
  sellBonus: 'Sell with bonus',
  roundEnd: 'Round end',
  stalled: 'No progress',
  fullHand: 'Full hand',
  claimable: 'Claimable post',
  ordersTargeting: 'Order targeting',
  drawPhase: 'Draw phase',
  scoutReturn: 'Scout return',
  postStates: 'Post states',
  finalRound: 'Final round',
  victory: 'Victory',
  defeat: 'Defeat',
}

export interface PreviewPlayer {
  id: string
  username: string
  is_bot?: boolean
  bot_profile?: 'easy' | 'medium' | 'hard' | 'aggressive'
}

export interface PreviewFixture<S> {
  state: S
  currentPlayerId: string
  localPlayerId: string
  players: PreviewPlayer[]
  disabled: boolean
  isOver: boolean
  winnerId: string | null
  isSpectator: boolean
  /** Team result of a finished cooperative game. */
  team?: { outcome: 'victory' | 'defeat' | 'completed'; score: number; max_score: number }
  /** The simultaneous phase the fixture is in (games with simultaneous phases). */
  phase?: SimultaneousPhase | null
}

export const LOCAL_ID = 'p-local'
export const SPECTATOR_ID = 'p-spectator'
const ADA = 'p-ada'
const BOT = 'p-bot'
const LIN = 'p-lin'

const PLAYERS_2P: PreviewPlayer[] = [
  { id: LOCAL_ID, username: 'you' },
  { id: BOT, username: 'sentinel', is_bot: true, bot_profile: 'hard' },
]

const PLAYERS_3P: PreviewPlayer[] = [
  { id: LOCAL_ID, username: 'you' },
  { id: ADA, username: 'ada' },
  { id: LIN, username: 'lin' },
]

// ---------------------------------------------------------------------------
// Root Access
// ---------------------------------------------------------------------------

const FULL_DECK = [
  'backdoor',
  'backdoor',
  'ping',
  'ping',
  'ping',
  'ping',
  'ping',
  'sniffer',
  'sniffer',
  'buffer_overflow',
  'buffer_overflow',
  'firewall',
  'firewall',
  'reboot',
  'reboot',
  'debugger',
  'debugger',
  'swap',
  'encrypted_key',
  'root',
]

/** Deck as the server sends it during play: blank entries plus a count. */
function hiddenDeck(n: number): Pick<RootAccessState, 'deck' | 'deck_count'> {
  return { deck: Array.from({ length: n }, () => ''), deck_count: n }
}

function emptyPiles(ids: string[]): Record<string, string[]> {
  return Object.fromEntries(ids.map(id => [id, []]))
}

function rootAccessBase(players: PreviewPlayer[]): RootAccessState {
  const ids = players.map(p => p.id)
  return {
    round: 1,
    phase: 'playing',
    players: ids,
    tokens: Object.fromEntries(ids.map(id => [id, 0])),
    eliminated: [],
    protected: [],
    backdoor_played_by: [],
    discard_piles: emptyPiles(ids),
    discard_order: [],
    set_aside_visible: [],
    ...hiddenDeck(12),
    hands: Object.fromEntries(ids.map(id => [id, []])),
    round_winner_id: null,
    game_winner_id: null,
  }
}

function withDiscards(
  state: RootAccessState,
  order: { player_id: string; card: string }[],
): RootAccessState {
  const piles = emptyPiles(state.players)
  for (const entry of order) piles[entry.player_id].push(entry.card)
  return { ...state, discard_order: order, discard_piles: piles }
}

function rootAccessFixtureRaw(scenario: CommonScenario): PreviewFixture<RootAccessState> {
  switch (scenario) {
    case 'start': {
      const state: RootAccessState = {
        ...rootAccessBase(PLAYERS_2P),
        set_aside_visible: ['sniffer', 'reboot', 'ping'],
        hands: { [LOCAL_ID]: ['ping', 'firewall'], [BOT]: [] },
      }
      return {
        state,
        currentPlayerId: LOCAL_ID,
        localPlayerId: LOCAL_ID,
        players: PLAYERS_2P,
        disabled: false,
        isOver: false,
        winnerId: null,
        isSpectator: false,
      }
    }
    case 'mid': {
      const base: RootAccessState = {
        ...rootAccessBase(PLAYERS_3P),
        round: 3,
        tokens: { [LOCAL_ID]: 2, [ADA]: 3, [LIN]: 1 },
        protected: [ADA],
        backdoor_played_by: [LIN],
        ...hiddenDeck(6),
        hands: { [LOCAL_ID]: ['encrypted_key', 'swap'], [ADA]: [], [LIN]: [] },
      }
      const state = withDiscards(base, [
        { player_id: ADA, card: 'ping' },
        { player_id: LIN, card: 'backdoor' },
        { player_id: LOCAL_ID, card: 'sniffer' },
        { player_id: ADA, card: 'firewall' },
        { player_id: LIN, card: 'buffer_overflow' },
      ])
      return {
        state,
        currentPlayerId: LOCAL_ID,
        localPlayerId: LOCAL_ID,
        players: PLAYERS_3P,
        disabled: false,
        isOver: false,
        winnerId: null,
        isSpectator: false,
      }
    }
    case 'myTurn': {
      const base: RootAccessState = {
        ...rootAccessBase(PLAYERS_2P),
        round: 2,
        tokens: { [LOCAL_ID]: 1, [BOT]: 2 },
        set_aside_visible: ['debugger', 'ping', 'backdoor'],
        ...hiddenDeck(8),
        hands: { [LOCAL_ID]: ['buffer_overflow', 'ping'], [BOT]: [] },
        // The bot's Ping guess is said beside its seat.
        last_play: {
          round: 2,
          index: 2,
          player_id: BOT,
          card: 'ping',
          target_player_id: LOCAL_ID,
          guess: 'firewall',
        },
      }
      const state = withDiscards(base, [
        { player_id: BOT, card: 'sniffer' },
        { player_id: LOCAL_ID, card: 'firewall' },
        { player_id: BOT, card: 'ping' },
      ])
      return {
        state,
        currentPlayerId: LOCAL_ID,
        localPlayerId: LOCAL_ID,
        players: PLAYERS_2P,
        disabled: false,
        isOver: false,
        winnerId: null,
        isSpectator: false,
      }
    }
    case 'opponentTurn': {
      const base: RootAccessState = {
        ...rootAccessBase(PLAYERS_2P),
        round: 2,
        tokens: { [LOCAL_ID]: 1, [BOT]: 2 },
        set_aside_visible: ['debugger', 'ping', 'backdoor'],
        ...hiddenDeck(7),
        hands: { [LOCAL_ID]: ['reboot'], [BOT]: [] },
        // The local player just sniffed the bot: the reveal dialog is up.
        private_reveals: { [LOCAL_ID]: 'swap' },
        last_play: {
          round: 2,
          index: 1,
          player_id: LOCAL_ID,
          card: 'sniffer',
          target_player_id: BOT,
        },
      }
      const state = withDiscards(base, [
        { player_id: BOT, card: 'ping' },
        { player_id: LOCAL_ID, card: 'sniffer' },
      ])
      return {
        state,
        currentPlayerId: BOT,
        localPlayerId: LOCAL_ID,
        players: PLAYERS_2P,
        disabled: true,
        isOver: false,
        winnerId: null,
        isSpectator: false,
      }
    }
    case 'gameOver': {
      const base: RootAccessState = {
        ...rootAccessBase(PLAYERS_2P),
        round: 9,
        phase: 'game_over',
        tokens: { [LOCAL_ID]: 7, [BOT]: 5 },
        eliminated: [BOT],
        ...hiddenDeck(3),
        hands: { [LOCAL_ID]: ['root'], [BOT]: [] },
        round_winner_id: LOCAL_ID,
        game_winner_id: LOCAL_ID,
      }
      const state = withDiscards(base, [
        { player_id: BOT, card: 'ping' },
        { player_id: LOCAL_ID, card: 'debugger' },
        { player_id: BOT, card: 'buffer_overflow' },
      ])
      return {
        state,
        currentPlayerId: LOCAL_ID,
        localPlayerId: LOCAL_ID,
        players: PLAYERS_2P,
        disabled: true,
        isOver: true,
        winnerId: LOCAL_ID,
        isSpectator: false,
      }
    }
    case 'spectator': {
      const mid = rootAccessFixtureRaw('mid')
      return {
        ...mid,
        state: { ...mid.state, hands: { [LOCAL_ID]: [], [ADA]: [], [LIN]: [] } },
        currentPlayerId: ADA,
        localPlayerId: SPECTATOR_ID,
        disabled: true,
        isSpectator: true,
      }
    }
  }
}

/** Adds the server's per-player hand sizes, derived from the fixture. */
function withHandCounts(f: PreviewFixture<RootAccessState>): PreviewFixture<RootAccessState> {
  const { state } = f
  const live = state.phase === 'playing'
  const hand_counts = Object.fromEntries(
    state.players.map(id => {
      if (state.eliminated.includes(id)) return [id, 0]
      const known = state.hands[id]?.length ?? 0
      if (known > 0) return [id, known]
      return [id, live && id === f.currentPlayerId ? 2 : 1]
    }),
  )
  return { ...f, state: { ...state, hand_counts } }
}

/**
 * The next round of a Root Access fixture, as the server sends it when a
 * round ends: round + 1, the winner's token added, a fresh deal.
 */
export function rootAccessEndRound(state: RootAccessState, winnerId: string): RootAccessState {
  return {
    ...state,
    round: state.round + 1,
    tokens: { ...state.tokens, [winnerId]: (state.tokens[winnerId] ?? 0) + 1 },
    round_winner_id: winnerId,
    last_round_backdoor_bonus_by: [],
    eliminated: [],
    protected: [],
    discard_order: [],
    discard_piles: emptyPiles(state.players),
  }
}

function rootAccessFixture(scenario: CommonScenario): PreviewFixture<RootAccessState> {
  return withHandCounts(rootAccessFixtureRaw(scenario))
}

// ---------------------------------------------------------------------------
// TicTacToe
// ---------------------------------------------------------------------------

function ticTacToeFixture(scenario: CommonScenario): PreviewFixture<TicTacToeState> {
  const marks = { [LOCAL_ID]: 'X', [ADA]: 'O' }
  const players: PreviewPlayer[] = [
    { id: LOCAL_ID, username: 'you' },
    { id: ADA, username: 'ada' },
  ]
  const common = {
    localPlayerId: LOCAL_ID,
    players,
    winnerId: null,
    isOver: false,
    isSpectator: false,
  }
  const e = ''
  switch (scenario) {
    case 'start':
      return {
        ...common,
        state: { board: [e, e, e, e, e, e, e, e, e], marks, players: [LOCAL_ID, ADA] },
        currentPlayerId: LOCAL_ID,
        disabled: false,
      }
    case 'mid':
    case 'myTurn':
      return {
        ...common,
        state: { board: ['X', e, 'O', e, 'X', e, e, 'O', e], marks, players: [LOCAL_ID, ADA] },
        currentPlayerId: LOCAL_ID,
        disabled: false,
      }
    case 'opponentTurn':
      return {
        ...common,
        state: { board: ['X', e, 'O', e, 'X', e, 'X', 'O', e], marks, players: [LOCAL_ID, ADA] },
        currentPlayerId: ADA,
        disabled: true,
      }
    case 'gameOver':
      return {
        ...common,
        state: {
          board: ['X', 'O', 'O', e, 'X', e, 'X', 'O', 'X'],
          marks,
          players: [LOCAL_ID, ADA],
        },
        currentPlayerId: ADA,
        disabled: true,
        isOver: true,
        winnerId: LOCAL_ID,
      }
    case 'spectator':
      return {
        ...common,
        state: { board: ['X', e, 'O', e, 'X', e, e, 'O', e], marks, players: [LOCAL_ID, ADA] },
        currentPlayerId: ADA,
        localPlayerId: SPECTATOR_ID,
        disabled: true,
        isSpectator: true,
      }
  }
}

const COMMON_SCENARIOS: readonly CommonScenario[] = [
  'start',
  'mid',
  'myTurn',
  'opponentTurn',
  'gameOver',
  'spectator',
]

/** Scenarios each game offers in the preview controls. */
export const GAME_SCENARIOS: Record<PreviewGame, readonly PreviewScenario[]> = {
  rootaccess: [...COMMON_SCENARIOS, 'roundEnd'],
  tictactoe: COMMON_SCENARIOS,
  centralyard: [
    'start',
    'mid',
    'sellBonus',
    'roundEnd',
    'stalled',
    'fullHand',
    'gameOver',
    'opponentTurn',
    'spectator',
  ],
  borderwatch: [
    'start',
    'mid',
    'claimable',
    'ordersTargeting',
    'drawPhase',
    'scoutReturn',
    'postStates',
    'gameOver',
    'opponentTurn',
    'spectator',
  ],
  containmentprotocol: ['start', 'mid', 'finalRound', 'victory', 'defeat', 'spectator'],
  bureaucracy: COMMON_SCENARIOS,
  forgedprovenance: COMMON_SCENARIOS,
}

type CentralYardScenario = Parameters<typeof centralYardFixture>[0]
type BorderwatchScenario = Parameters<typeof borderwatchFixture>[0]

export function getFixture(game: PreviewGame, scenario: PreviewScenario): PreviewFixture<unknown> {
  // Scenarios a game does not offer (from a stale URL) fall back to mid-game.
  const offered = GAME_SCENARIOS[game].includes(scenario) || scenario === 'myTurn'
  if (game === 'centralyard') {
    return centralYardFixture((offered ? scenario : 'mid') as CentralYardScenario)
  }
  if (game === 'borderwatch') {
    return borderwatchFixture((offered ? scenario : 'mid') as BorderwatchScenario)
  }
  if (game === 'containmentprotocol') return protocolFixture(offered ? scenario : 'mid')
  if (game === 'bureaucracy') return bureaucracyFixture(offered ? scenario : 'mid')
  if (game === 'forgedprovenance') return forgedProvenanceFixture(offered ? scenario : 'mid')
  // Root Access shows its round summary when the round number goes up, so
  // the preview starts from "my turn" and then ends the round (see
  // rootAccessEndRound).
  if (game === 'rootaccess' && scenario === 'roundEnd') return rootAccessFixture('myTurn')
  // Games without a scenario fall back to their mid-game fixture.
  const s = (GAME_SCENARIOS[game].includes(scenario) ? scenario : 'mid') as CommonScenario
  return game === 'rootaccess' ? rootAccessFixture(s) : ticTacToeFixture(s)
}

// ---------------------------------------------------------------------------
// Local "fake server" reducers so moves in the preview animate end to end.
// They only cover what the preview needs to exercise motion, not game rules.
// ---------------------------------------------------------------------------

function bumpCount(state: RootAccessState, playerId: string, delta: number) {
  const counts = state.hand_counts ?? {}
  return { ...counts, [playerId]: Math.max(0, (counts[playerId] ?? 1) + delta) }
}

export function applyRootAccessPlay(
  state: RootAccessState,
  playerId: string,
  card: string,
): RootAccessState {
  const hand = [...(state.hands[playerId] ?? [])]
  const idx = hand.indexOf(card)
  if (idx >= 0) hand.splice(idx, 1)
  const order = [...(state.discard_order ?? []), { player_id: playerId, card }]
  const piles = {
    ...state.discard_piles,
    [playerId]: [...(state.discard_piles[playerId] ?? []), card],
  }
  return {
    ...state,
    hands: { ...state.hands, [playerId]: hand },
    discard_order: order,
    discard_piles: piles,
    protected: state.protected.filter(id => id !== playerId),
    hand_counts: bumpCount(state, playerId, -1),
  }
}

export function applyRootAccessDraw(state: RootAccessState, playerId: string): RootAccessState {
  const left = state.deck_count ?? state.deck.length
  if (left === 0) return state
  // Deck contents are hidden, so the preview picks the drawn card itself.
  const drawn = FULL_DECK[(left * 7) % FULL_DECK.length]
  const hand = [...(state.hands[playerId] ?? [])]
  // Opponent hands are filtered to [] by the server; keep that shape.
  if (playerId === LOCAL_ID) hand.push(drawn)
  return {
    ...state,
    ...hiddenDeck(left - 1),
    hands: { ...state.hands, [playerId]: hand },
    hand_counts: bumpCount(state, playerId, 1),
  }
}

export function applyTicTacToeMove(
  state: TicTacToeState,
  playerId: string,
  cell: number,
): TicTacToeState {
  if (state.board[cell] !== '') return state
  const board = [...state.board]
  board[cell] = state.marks[playerId] ?? 'X'
  return { ...state, board }
}
