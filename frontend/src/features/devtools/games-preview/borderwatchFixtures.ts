import type { BorderwatchState } from '@/games/registry'
import { LOCAL_ID, type PreviewFixture, type PreviewPlayer, SPECTATOR_ID } from './fixtures'

// ---------------------------------------------------------------------------
// Borderwatch fixtures: filtered views as the server sends them to the local
// player (opponent hand and deck order hidden, counts visible).
// ---------------------------------------------------------------------------

const BOT = 'p-bot'

type Post = BorderwatchState['posts'][number]
type Side = Post['sides'][string]
type Tier = Side['formation']['tier']

// A function, not a constant: fixtures.ts imports this module, so its
// exports are not initialised yet while this module evaluates.
function previewPlayers(): PreviewPlayer[] {
  return [
    { id: LOCAL_ID, username: 'you' },
    { id: BOT, username: 'marshal', is_bot: true, bot_profile: 'hard' },
  ]
}

type Scenario =
  | 'start'
  | 'mid'
  | 'myTurn'
  | 'opponentTurn'
  | 'claimable'
  | 'ordersTargeting'
  | 'drawPhase'
  | 'scoutReturn'
  | 'postStates'
  | 'gameOver'
  | 'spectator'

const FACTIONS = ['CRIMSON', 'SAPPHIRE', 'EMERALD', 'AMBER', 'PURPLE', 'SLATE']
const ALL_TROOPS = FACTIONS.flatMap(f => Array.from({ length: 9 }, (_, i) => `${f}_${i + 1}`))
const ALL_ORDERS = [
  'ORD_CHAMPION',
  'ORD_CHAMPION',
  'ORD_VANGUARD',
  'ORD_SQUIRE',
  'ORD_BLIZZARD',
  'ORD_TRENCH',
  'ORD_SCOUT',
  'ORD_REDEPLOY',
  'ORD_AMBUSH',
  'ORD_DEFECTOR',
]

// ---------------------------------------------------------------------------
// Rough formation evaluator for the preview. It is close enough to show
// plausible hints; the engine computes the real ones.
// ---------------------------------------------------------------------------

const TIER_RANK: Record<Exclude<Tier, ''>, number> = {
  color_run: 5,
  same_value: 4,
  color: 3,
  run: 2,
  sum: 1,
}

const WILD_MAX: Record<string, number> = { ORD_CHAMPION: 9, ORD_VANGUARD: 7, ORD_SQUIRE: 3 }

function parse(card: string) {
  const m = /^([A-Z]+)_([1-9])$/.exec(card)
  return m ? { faction: m[1], value: Number(m[2]) } : null
}

function evaluate(cards: string[], capacity: number, blizzard: boolean) {
  const troops = cards.map(parse).filter((x): x is NonNullable<typeof x> => x !== null)
  const wilds = cards.filter(c => c in WILD_MAX)
  const values = troops.map(t => t.value)
  const missing = capacity - cards.length
  const sameFaction = new Set(troops.map(t => t.faction)).size <= 1
  const distinct = new Set(values).size === values.length
  const span = values.length ? Math.max(...values) - Math.min(...values) : 0
  const runOk = distinct && span <= capacity - 1
  const sameValue = new Set(values).size <= 1
  const base = values.reduce((a, b) => a + b, 0) + wilds.reduce((a, w) => a + WILD_MAX[w], 0)

  let tier: Exclude<Tier, ''> = 'sum'
  if (!blizzard) {
    if (sameFaction && runOk) tier = 'color_run'
    else if (sameValue && values.length > 0) tier = 'same_value'
    else if (sameFaction) tier = 'color'
    else if (runOk) tier = 'run'
  }
  let sum = base + missing * 9
  if (tier === 'color_run' || tier === 'run') {
    const start = Math.min(values.length ? Math.min(...values) : 9, 10 - capacity)
    sum = Array.from({ length: capacity }, (_, i) => start + i).reduce((a, b) => a + b, 0)
    if (missing === 0) sum = base
  } else if (tier === 'same_value') {
    sum = (values[0] ?? 9) * capacity
  }
  return { tier, sum: missing === 0 ? base : sum }
}

function side(cards: string[], capacity: number, blizzard: boolean, filledAt = 0): Side {
  const complete = cards.length === capacity
  return {
    cards,
    filled_at: complete ? filledAt || 1 : 0,
    complete,
    formation: evaluate(cards, capacity, blizzard),
  }
}

function beats(a: Side, b: Side): boolean {
  const ra = a.formation.tier ? TIER_RANK[a.formation.tier] : 0
  const rb = b.formation.tier ? TIER_RANK[b.formation.tier] : 0
  if (ra !== rb) return ra > rb
  if (a.formation.sum !== b.formation.sum) return a.formation.sum > b.formation.sum
  return a.filled_at < b.filled_at
}

/** Who may claim the post: the stronger full side, or a full side no completion can reach. */
function claimable(post: Post, players: string[]): string {
  if (post.owner) return ''
  const [a, b] = players.map(p => post.sides[p])
  if (!a || !b) return ''
  if (a.complete && b.complete) return beats(a, b) ? players[0] : players[1]
  if (a.complete && !b.complete && beats(a, { ...b, filled_at: Number.MAX_SAFE_INTEGER })) {
    return a.formation.tier === 'color_run' && a.formation.sum >= 24 ? players[0] : ''
  }
  if (b.complete && !a.complete && beats(b, { ...a, filled_at: Number.MAX_SAFE_INTEGER })) {
    return b.formation.tier === 'color_run' && b.formation.sum >= 24 ? players[1] : ''
  }
  return ''
}

function post(
  me: string[],
  opp: string[],
  opts: { owner?: string; blizzard?: boolean; trench?: boolean; claimableBy?: string } = {},
): Post {
  const capacity = opts.trench ? 4 : 3
  const blizzard = opts.blizzard ?? false
  const p: Post = {
    owner: opts.owner ?? '',
    blizzard,
    trench: opts.trench ?? false,
    capacity,
    sides: {
      [LOCAL_ID]: side(me, capacity, blizzard, 10),
      [BOT]: side(opp, capacity, blizzard, 12),
    },
    claimable_by: '',
  }
  p.claimable_by = opts.claimableBy ?? claimable(p, [LOCAL_ID, BOT])
  return p
}

const EMPTY_POSTS = (): Post[] => Array.from({ length: 9 }, () => post([], []))

function base(mode: 'base' | 'orders', hand: string[], posts: Post[]): BorderwatchState {
  const handLimit = mode === 'orders' ? 7 : 6
  return {
    players: [LOCAL_ID, BOT],
    mode,
    hand_limit: handLimit,
    phase: 'claim',
    turn: 1,
    seq: 0,
    posts,
    hands: { [LOCAL_ID]: hand, [BOT]: [] },
    hand_counts: { [LOCAL_ID]: hand.length, [BOT]: handLimit },
    hand_orders: { [LOCAL_ID]: hand.filter(c => c.startsWith('ORD_')).length, [BOT]: 0 },
    decks: { troop: [], order: [] },
    troop_count: 54 - 2 * handLimit,
    order_count: mode === 'orders' ? 10 : 0,
    discard: [],
    orders_played: { [LOCAL_ID]: 0, [BOT]: 0 },
    champion_played: { [LOCAL_ID]: false, [BOT]: false },
    scout_left: 0,
    scout_drawn: [],
    known_top: {
      [LOCAL_ID]: { troop: [], order: [] },
      [BOT]: { troop: [], order: [] },
    },
    passes: 0,
    last_action: null,
    winner_id: '',
    win_reason: '',
  }
}

function midPosts(): Post[] {
  return [
    post(['SAPPHIRE_4', 'SAPPHIRE_5'], ['AMBER_2', 'ORD_SQUIRE']),
    post(['CRIMSON_1', 'SLATE_3', 'PURPLE_2'], ['EMERALD_7', 'EMERALD_8', 'EMERALD_9'], {
      owner: BOT,
    }),
    post(['CRIMSON_9', 'CRIMSON_8', 'CRIMSON_7'], ['AMBER_5'], { claimableBy: '' }),
    post(['SLATE_9'], ['PURPLE_9', 'SAPPHIRE_9'], { blizzard: true }),
    post([], []),
    post(['AMBER_6', 'AMBER_7', 'AMBER_8'], ['CRIMSON_4', 'EMERALD_4', 'SLATE_4'], {
      trench: true,
    }),
    post(['PURPLE_5', 'PURPLE_6', 'PURPLE_7'], ['SAPPHIRE_1', 'SAPPHIRE_2', 'EMERALD_1'], {
      owner: LOCAL_ID,
    }),
    post([], ['SLATE_6', 'SLATE_7']),
    post(['EMERALD_2'], []),
  ]
}

/**
 * One post per state, for the post design work (#620): empty, fought over,
 * claimable by each player, secured by each, and each terrain.
 */
const POST_STATES_HAND = [
  'CRIMSON_2',
  'CRIMSON_3',
  'EMERALD_3',
  'PURPLE_8',
  'SLATE_6',
  'PURPLE_4',
  'ORD_DEFECTOR',
]

function postStatePosts(): Post[] {
  return [
    post([], []),
    post(['SAPPHIRE_4', 'SAPPHIRE_5'], ['AMBER_2', 'ORD_SQUIRE']),
    post(['CRIMSON_9', 'CRIMSON_8', 'CRIMSON_7'], ['EMERALD_4', 'EMERALD_5', 'AMBER_6'], {
      claimableBy: LOCAL_ID,
    }),
    post(['SLATE_1', 'AMBER_3', 'PURPLE_2'], ['EMERALD_7', 'EMERALD_8', 'EMERALD_9'], {
      claimableBy: BOT,
    }),
    post(['PURPLE_5', 'PURPLE_6', 'PURPLE_7'], ['SAPPHIRE_1', 'SAPPHIRE_2', 'EMERALD_1'], {
      owner: LOCAL_ID,
    }),
    post(['CRIMSON_1', 'SLATE_3', 'PURPLE_3'], ['AMBER_7', 'AMBER_8', 'AMBER_9'], {
      owner: BOT,
    }),
    post(['SLATE_9'], ['PURPLE_9', 'SAPPHIRE_9'], { blizzard: true }),
    // The game has one Trench, so terrain on a secured post shares it.
    post(
      ['SLATE_8', 'SLATE_7', 'CRIMSON_5', 'SAPPHIRE_8'],
      ['SLATE_5', 'SAPPHIRE_3', 'SAPPHIRE_6', 'EMERALD_2'],
      { trench: true, owner: BOT },
    ),
    post(['AMBER_4', 'AMBER_5'], []),
  ]
}

function mid(): BorderwatchState {
  const hand = [
    'CRIMSON_6',
    'SAPPHIRE_6',
    'EMERALD_5',
    'AMBER_3',
    'PURPLE_8',
    'SLATE_5',
    'ORD_DEFECTOR',
  ]
  const s = base('orders', hand, midPosts())
  return {
    ...s,
    turn: 22,
    seq: 22,
    hand_counts: { [LOCAL_ID]: 7, [BOT]: 7 },
    hand_orders: { [LOCAL_ID]: 1, [BOT]: 1 },
    troop_count: 13,
    order_count: 4,
    discard: ['AMBER_1', 'ORD_AMBUSH'],
    orders_played: { [LOCAL_ID]: 1, [BOT]: 3 },
    last_action: { player_id: BOT, action: 'play', card: 'SLATE_7', post: 7 },
  }
}

function fixture(
  state: BorderwatchState,
  currentPlayerId: string,
  extra: Partial<PreviewFixture<BorderwatchState>> = {},
): PreviewFixture<BorderwatchState> {
  return {
    state,
    currentPlayerId,
    localPlayerId: LOCAL_ID,
    players: previewPlayers(),
    disabled: currentPlayerId !== LOCAL_ID,
    isOver: false,
    winnerId: null,
    isSpectator: false,
    ...extra,
  }
}

export function borderwatchFixture(scenario: Scenario): PreviewFixture<BorderwatchState> {
  switch (scenario) {
    case 'start': {
      const hand = ['CRIMSON_3', 'CRIMSON_4', 'SAPPHIRE_8', 'EMERALD_6', 'AMBER_6', 'SLATE_2']
      return fixture(base('base', hand, EMPTY_POSTS()), LOCAL_ID)
    }
    case 'mid':
    case 'myTurn':
      return fixture(mid(), LOCAL_ID)
    case 'opponentTurn': {
      const s = mid()
      return fixture(
        {
          ...s,
          last_action: { player_id: LOCAL_ID, action: 'draw', deck: 'troop' },
        },
        BOT,
      )
    }
    case 'claimable': {
      const s = mid()
      const posts = s.posts.map((p, i) => (i === 2 ? { ...p, claimable_by: LOCAL_ID } : p))
      return fixture(
        {
          ...s,
          posts,
          last_action: { player_id: BOT, action: 'draw', deck: 'troop' },
        },
        LOCAL_ID,
      )
    }
    case 'ordersTargeting': {
      const s = mid()
      const hand = [
        'ORD_AMBUSH',
        'ORD_REDEPLOY',
        'ORD_DEFECTOR',
        'ORD_SCOUT',
        'ORD_CHAMPION',
        'ORD_VANGUARD',
        'CRIMSON_6',
      ]
      return fixture(
        {
          ...s,
          hands: { [LOCAL_ID]: hand, [BOT]: [] },
          hand_orders: { [LOCAL_ID]: 6, [BOT]: 0 },
          discard: ['AMBER_1'],
          order_count: 0,
          orders_played: { [LOCAL_ID]: 1, [BOT]: 2 },
          last_action: { player_id: BOT, action: 'play', card: 'ORD_SQUIRE', post: 0 },
        },
        LOCAL_ID,
      )
    }
    case 'drawPhase': {
      const s = mid()
      const hand = s.hands[LOCAL_ID].filter(c => c !== 'SLATE_5')
      const posts = s.posts.map((p, i) => (i === 4 ? post(['SLATE_5'], []) : p))
      return fixture(
        {
          ...s,
          phase: 'draw',
          posts,
          hands: { [LOCAL_ID]: hand, [BOT]: [] },
          hand_counts: { [LOCAL_ID]: hand.length, [BOT]: 7 },
          last_action: { player_id: LOCAL_ID, action: 'play', card: 'SLATE_5', post: 4 },
        },
        LOCAL_ID,
      )
    }
    case 'postStates': {
      const s = mid()
      return fixture(
        {
          ...s,
          posts: postStatePosts(),
          hands: { [LOCAL_ID]: POST_STATES_HAND, [BOT]: [] },
          last_action: { player_id: BOT, action: 'draw', deck: 'troop' },
        },
        LOCAL_ID,
      )
    }
    case 'scoutReturn': {
      const s = mid()
      const drawn = ['CRIMSON_5', 'ORD_CHAMPION', 'SAPPHIRE_7']
      const hand = [...s.hands[LOCAL_ID].filter(c => c !== 'ORD_DEFECTOR'), ...drawn]
      return fixture(
        {
          ...s,
          phase: 'scout_return',
          hands: { [LOCAL_ID]: hand, [BOT]: [] },
          hand_counts: { [LOCAL_ID]: hand.length, [BOT]: 7 },
          hand_orders: { [LOCAL_ID]: 1, [BOT]: 1 },
          scout_drawn: drawn,
          scout_left: 0,
          troop_count: 11,
          order_count: 3,
          orders_played: { [LOCAL_ID]: 2, [BOT]: 3 },
          discard: [...s.discard, 'ORD_SCOUT'],
          last_action: { player_id: LOCAL_ID, action: 'scout_draw', deck: 'troop' },
        },
        LOCAL_ID,
      )
    }
    case 'gameOver': {
      const s = mid()
      const posts = s.posts.map((p, i) => {
        if (i === 2) return { ...p, owner: LOCAL_ID }
        if (i === 3) {
          return post(
            ['SLATE_9', 'SLATE_8', 'CRIMSON_5'],
            ['PURPLE_9', 'SAPPHIRE_9', 'SAPPHIRE_3'],
            {
              blizzard: true,
              owner: LOCAL_ID,
            },
          )
        }
        if (i === 4) {
          return post(['AMBER_4', 'PURPLE_4', 'SAPPHIRE_7'], ['PURPLE_1', 'SLATE_1', 'CRIMSON_2'], {
            owner: LOCAL_ID,
          })
        }
        return p
      })
      return fixture(
        {
          ...s,
          phase: 'game_over',
          posts,
          winner_id: LOCAL_ID,
          win_reason: 'line',
          last_action: { player_id: LOCAL_ID, action: 'claim', post: 4 },
        },
        LOCAL_ID,
        { isOver: true, disabled: true, winnerId: LOCAL_ID },
      )
    }
    case 'spectator': {
      const s = mid()
      return fixture({ ...s, hands: { [LOCAL_ID]: [], [BOT]: [] } }, BOT, {
        localPlayerId: SPECTATOR_ID,
        disabled: true,
        isSpectator: true,
      })
    }
  }
}

// ---------------------------------------------------------------------------
// Tiny local reducer so the preview can be clicked through. It follows the
// turn structure and card effects roughly; it is not a rules implementation.
// ---------------------------------------------------------------------------

function visibleCards(s: BorderwatchState): Set<string> {
  const seen = new Set<string>(s.discard)
  for (const p of s.posts)
    for (const sd of Object.values(p.sides)) for (const c of sd.cards) seen.add(c)
  for (const h of Object.values(s.hands)) for (const c of h) seen.add(c)
  for (const p of s.posts) {
    if (p.blizzard) seen.add('ORD_BLIZZARD')
    if (p.trench) seen.add('ORD_TRENCH')
  }
  return seen
}

/** A card nobody can see yet, standing in for the top of a deck. */
function nextFromDeck(s: BorderwatchState, deck: 'troop' | 'order', skip = 0): string {
  const seen = visibleCards(s)
  const pool = (deck === 'troop' ? ALL_TROOPS : ALL_ORDERS).filter(c => !seen.has(c))
  return pool[(s.turn * 7 + skip) % Math.max(1, pool.length)] ?? 'CRIMSON_1'
}

function rebuildPost(p: Post, players: string[]): Post {
  const sides: Post['sides'] = {}
  for (const pid of players) {
    const old = p.sides[pid] ?? side([], p.capacity, p.blizzard)
    const next = side(old.cards, p.capacity, p.blizzard, old.filled_at || 100)
    sides[pid] = next
  }
  const rebuilt = { ...p, sides }
  return { ...rebuilt, claimable_by: claimable(rebuilt, players) }
}

function winCheck(s: BorderwatchState, playerId: string): BorderwatchState {
  const owned = s.posts.map(p => p.owner === playerId)
  const line = owned.some((o, i) => o && owned[i + 1] && owned[i + 2])
  const count = owned.filter(Boolean).length
  if (line || count >= 5) {
    return { ...s, phase: 'game_over', winner_id: playerId, win_reason: line ? 'line' : 'majority' }
  }
  return s
}

interface Step {
  state: BorderwatchState
  /** True when the move ended the mover's turn. */
  passed: boolean
}

function endTurn(s: BorderwatchState): Step {
  return {
    state: { ...s, phase: 'claim', turn: s.turn + 1, scout_drawn: [], scout_left: 0 },
    passed: true,
  }
}

function drawInto(
  s: BorderwatchState,
  playerId: string,
  deck: 'troop' | 'order',
): BorderwatchState {
  const isLocal = playerId === LOCAL_ID
  const card = nextFromDeck(s, deck)
  const hand = isLocal ? [...(s.hands[playerId] ?? []), card] : []
  return {
    ...s,
    hands: { ...s.hands, [playerId]: hand },
    hand_counts: { ...s.hand_counts, [playerId]: (s.hand_counts[playerId] ?? 0) + 1 },
    hand_orders:
      deck === 'order'
        ? { ...s.hand_orders, [playerId]: (s.hand_orders[playerId] ?? 0) + 1 }
        : s.hand_orders,
    troop_count: deck === 'troop' ? Math.max(0, s.troop_count - 1) : s.troop_count,
    order_count: deck === 'order' ? Math.max(0, s.order_count - 1) : s.order_count,
  }
}

/** After a play: the draw phase when both decks have cards, else an automatic draw. */
function afterPlay(s: BorderwatchState, playerId: string): Step {
  const both = s.mode === 'orders' && s.troop_count > 0 && s.order_count > 0
  if (both && playerId === LOCAL_ID) return { state: { ...s, phase: 'draw' }, passed: false }
  const deck = s.troop_count > 0 ? 'troop' : s.order_count > 0 ? 'order' : null
  return endTurn(deck ? drawInto(s, playerId, deck) : s)
}

function withCards(s: BorderwatchState, postIdx: number, pid: string, cards: string[]): Post[] {
  return s.posts.map((p, i) =>
    i === postIdx
      ? rebuildPost({ ...p, sides: { ...p.sides, [pid]: { ...p.sides[pid], cards } } }, s.players)
      : p,
  )
}

/**
 * Applies a move and returns the next state plus whose turn it is. Moves that
 * keep the turn (claims, the draw and Scout Report steps) return the mover.
 */
export function applyBorderwatchMove(
  s0: BorderwatchState,
  playerId: string,
  payload: Record<string, unknown>,
): { state: BorderwatchState; currentPlayerId: string } {
  const isLocal = playerId === LOCAL_ID
  const opp = s0.players.find(p => p !== playerId) ?? playerId
  const action = String(payload.action)
  const card = String(payload.card ?? '')
  const postIdx = Number(payload.post ?? -1)
  const target = String(payload.target ?? '')
  const toPost = Number(payload.to_post ?? -1)
  let s: BorderwatchState = { ...s0, seq: (s0.seq ?? 0) + 1 }
  const lastAction = { player_id: playerId, action } as NonNullable<BorderwatchState['last_action']>

  const removeFromHand = (st: BorderwatchState, c: string): BorderwatchState => {
    const hand = [...(st.hands[playerId] ?? [])]
    if (isLocal) hand.splice(hand.indexOf(c), 1)
    return {
      ...st,
      hands: { ...st.hands, [playerId]: isLocal ? hand : [] },
      hand_counts: {
        ...st.hand_counts,
        [playerId]: Math.max(0, (st.hand_counts[playerId] ?? 1) - 1),
      },
      hand_orders: c.startsWith('ORD_')
        ? { ...st.hand_orders, [playerId]: Math.max(0, (st.hand_orders[playerId] ?? 1) - 1) }
        : st.hand_orders,
      orders_played: c.startsWith('ORD_')
        ? { ...st.orders_played, [playerId]: (st.orders_played[playerId] ?? 0) + 1 }
        : st.orders_played,
      champion_played:
        c === 'ORD_CHAMPION' ? { ...st.champion_played, [playerId]: true } : st.champion_played,
    }
  }

  if (action === 'claim') {
    s = {
      ...s,
      posts: s.posts.map((p, i) =>
        i === postIdx ? { ...p, owner: playerId, claimable_by: '' } : p,
      ),
      last_action: { ...lastAction, post: postIdx },
    }
    return { state: winCheck(s, playerId), currentPlayerId: playerId }
  }

  if (action === 'pass') {
    return finish(endTurn({ ...s, passes: (s.passes ?? 0) + 1, last_action: lastAction }))
  }

  if (action === 'draw' || action === 'scout_draw') {
    const deck = payload.deck === 'order' ? 'order' : 'troop'
    s = drawInto({ ...s, last_action: { ...lastAction, deck } }, playerId, deck)
    if (action === 'draw') return finish(endTurn(s))
    const handNow = s.hands[playerId] ?? []
    const drawnCard = handNow[handNow.length - 1] ?? ''
    const left = Math.max(0, s.scout_left - 1)
    const decksEmpty = s.troop_count + s.order_count === 0
    s = {
      ...s,
      scout_left: left,
      scout_drawn: [...s.scout_drawn, drawnCard],
      phase: left === 0 || decksEmpty ? 'scout_return' : 'scout_draw',
    }
    return { state: s, currentPlayerId: playerId }
  }

  if (action === 'scout_return') {
    const cards = (payload.cards as string[]) ?? []
    let st = s
    for (const c of cards) {
      const hand = [...(st.hands[playerId] ?? [])]
      hand.splice(hand.indexOf(c), 1)
      st = {
        ...st,
        hands: { ...st.hands, [playerId]: hand },
        hand_counts: { ...st.hand_counts, [playerId]: hand.length },
        troop_count: c.startsWith('ORD_') ? st.troop_count : st.troop_count + 1,
        order_count: c.startsWith('ORD_') ? st.order_count + 1 : st.order_count,
      }
    }
    const top = { troop: [] as string[], order: [] as string[] }
    for (const c of [...cards].reverse()) (c.startsWith('ORD_') ? top.order : top.troop).unshift(c)
    st = {
      ...st,
      known_top: { ...st.known_top, [playerId]: top },
      last_action: {
        ...lastAction,
        decks: cards.map(c => (c.startsWith('ORD_') ? 'order' : 'troop')),
      },
    }
    return finish(endTurn(st))
  }

  // action === 'play'
  s = removeFromHand(s, card)
  s = { ...s, last_action: { ...lastAction, card } }
  if (card === 'ORD_BLIZZARD' || card === 'ORD_TRENCH') {
    s = {
      ...s,
      posts: s.posts.map((p, i) =>
        i === postIdx
          ? rebuildPost(
              card === 'ORD_BLIZZARD'
                ? { ...p, blizzard: true }
                : { ...p, trench: true, capacity: 4 },
              s.players,
            )
          : p,
      ),
      last_action: { ...lastAction, card, post: postIdx },
    }
    return finish(afterPlay(s, playerId))
  }
  if (card === 'ORD_SCOUT') {
    const total = s.troop_count + (s.mode === 'orders' ? s.order_count : 0)
    s = { ...s, discard: [...s.discard, card], scout_left: Math.min(3, total), phase: 'scout_draw' }
    return { state: s, currentPlayerId: playerId }
  }
  if (card === 'ORD_AMBUSH' || card === 'ORD_REDEPLOY' || card === 'ORD_DEFECTOR') {
    const owner = card === 'ORD_REDEPLOY' ? playerId : opp
    const from = s.posts[postIdx].sides[owner]?.cards ?? []
    const rest = [...from]
    rest.splice(rest.indexOf(target), 1)
    s = { ...s, posts: withCards(s, postIdx, owner, rest) }
    if (card === 'ORD_AMBUSH' || toPost < 0) {
      s = { ...s, discard: [...s.discard, target] }
    } else {
      const dest = s.posts[toPost].sides[playerId]?.cards ?? []
      s = { ...s, posts: withCards(s, toPost, playerId, [...dest, target]) }
    }
    s = {
      ...s,
      discard: [...s.discard, card],
      last_action: { ...lastAction, card, post: postIdx, target, to_post: toPost },
    }
    return finish(afterPlay(s, playerId))
  }
  // Troop or wild card.
  const cards = s.posts[postIdx]?.sides[playerId]?.cards ?? []
  s = {
    ...s,
    posts: withCards(s, postIdx, playerId, [...cards, card]),
    last_action: { ...lastAction, card, post: postIdx },
  }
  return finish(afterPlay(s, playerId))

  function finish(step: Step): { state: BorderwatchState; currentPlayerId: string } {
    return { state: step.state, currentPlayerId: step.passed ? opp : playerId }
  }
}

/** The preview opponent: claims what it can, then plays an unseen troop on its first open post. */
export function borderwatchOpponentMove(
  s: BorderwatchState,
  botId: string,
): Record<string, unknown> {
  const claim = s.posts.findIndex(p => p.claimable_by === botId && !p.owner)
  if (claim >= 0) return { action: 'claim', post: claim }
  const open = s.posts.findIndex(p => !p.owner && (p.sides[botId]?.cards.length ?? 0) < p.capacity)
  if (open < 0 || (s.hand_counts[botId] ?? 0) === 0) return { action: 'pass' }
  return { action: 'play', card: nextFromDeck(s, 'troop', 3), post: open }
}
