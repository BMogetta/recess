import type { CentralYardState } from '@/games/registry'
import { LOCAL_ID, type PreviewFixture, type PreviewPlayer, SPECTATOR_ID } from './fixtures'

// ---------------------------------------------------------------------------
// Central Yard fixtures: filtered views as the server sends them to the
// local player (opponent hand, deck order and bonus values hidden).
// ---------------------------------------------------------------------------

const BOT = 'p-bot'

// A function, not a constant: fixtures.ts imports this module, so its
// exports are not initialised yet while this module evaluates.
function previewPlayers(): PreviewPlayer[] {
  return [
    { id: LOCAL_ID, username: 'you' },
    { id: BOT, username: 'warden', is_bot: true, bot_profile: 'hard' },
  ]
}

type Scenario =
  | 'start'
  | 'mid'
  | 'myTurn'
  | 'opponentTurn'
  | 'sellBonus'
  | 'roundEnd'
  | 'stalled'
  | 'fullHand'
  | 'gameOver'
  | 'spectator'

const FULL_STACKS: Record<string, number[]> = {
  GOOD_PHONE: [7, 7, 5, 5, 5],
  GOOD_PILLS: [6, 6, 5, 5, 5],
  GOOD_SHIV: [5, 5, 5, 5, 5],
  GOOD_CLOTHES: [5, 3, 3, 2, 2, 1, 1],
  GOOD_TEA: [5, 3, 3, 2, 2, 1, 1],
  GOOD_CIGS: [4, 3, 2, 1, 1, 1, 1, 1, 1],
}

const NO_BONUS = { BON_3: [], BON_4: [], BON_5: [] }
const FULL_BONUS = { BON_3: 7, BON_4: 6, BON_5: 5 }

function base(hand: string[], botHand: number): CentralYardState {
  return {
    players: [LOCAL_ID, BOT],
    mode: 'standard',
    seals_to_win: 2,
    seals: { [LOCAL_ID]: 0, [BOT]: 0 },
    round: 1,
    phase: 'playing',
    round_starter: LOCAL_ID,
    round_turns: 0,
    hands: { [LOCAL_ID]: hand, [BOT]: [] },
    hand_counts: { [LOCAL_ID]: hand.length, [BOT]: botHand },
    favors: { [LOCAL_ID]: 0, [BOT]: 0 },
    market: ['UTIL_GUARD', 'UTIL_GUARD', 'UTIL_GUARD', 'GOOD_TEA', 'GOOD_PHONE'],
    deck: [],
    deck_count: 40,
    discard: [],
    goods_tokens: { ...FULL_STACKS },
    bonus_stacks: NO_BONUS,
    bonus_counts: { ...FULL_BONUS },
    earned: { [LOCAL_ID]: { goods: [], bonus: [] }, [BOT]: { goods: [], bonus: [] } },
    known_cards: { [LOCAL_ID]: [], [BOT]: [] },
    last_action: null,
    last_round: null,
    rounds: [],
    winner_id: '',
    forfeit: '',
  }
}

function mid(): CentralYardState {
  const s = base(['GOOD_SHIV', 'GOOD_TEA', 'GOOD_TEA', 'GOOD_CIGS', 'GOOD_CIGS', 'GOOD_CLOTHES'], 5)
  return {
    ...s,
    round: 2,
    round_starter: BOT,
    round_turns: 11,
    seals: { [LOCAL_ID]: 1, [BOT]: 0 },
    favors: { [LOCAL_ID]: 3, [BOT]: 2 },
    market: ['UTIL_GUARD', 'GOOD_CLOTHES', 'GOOD_SHIV', 'GOOD_SHIV', 'GOOD_TEA'],
    deck_count: 22,
    discard: ['GOOD_TEA', 'GOOD_TEA', 'GOOD_PHONE', 'GOOD_PHONE'],
    goods_tokens: { ...FULL_STACKS, GOOD_TEA: [3, 2, 2, 1, 1], GOOD_PHONE: [5, 5, 5] },
    earned: {
      [LOCAL_ID]: {
        goods: [
          { good: 'GOOD_TEA', value: 5 },
          { good: 'GOOD_TEA', value: 3 },
        ],
        bonus: [],
      },
      [BOT]: {
        goods: [
          { good: 'GOOD_PHONE', value: 7 },
          { good: 'GOOD_PHONE', value: 7 },
        ],
        bonus: [],
      },
    },
    known_cards: { [LOCAL_ID]: ['GOOD_SHIV'], [BOT]: ['GOOD_PILLS'] },
    last_action: {
      player_id: BOT,
      action: 'take_good',
      slots: [1],
      taken: ['GOOD_PILLS'],
      refilled: [1],
    },
  }
}

function roundOneSummary(winner: string, round: number, seals: Record<string, number>) {
  return {
    round,
    winner_id: winner,
    decided_by: 'points' as const,
    reason: 'stacks_empty' as const,
    yard_control_holder: winner,
    scores: {
      [LOCAL_ID]: {
        goods: 38,
        bonus: 9,
        yard_control: winner === LOCAL_ID ? 5 : 0,
        total: winner === LOCAL_ID ? 52 : 47,
        goods_tokens: 9,
        bonus_tokens: 2,
        favors: winner === LOCAL_ID ? 4 : 2,
      },
      [BOT]: {
        goods: 35,
        bonus: 6,
        yard_control: winner === BOT ? 5 : 0,
        total: winner === BOT ? 46 : 41,
        goods_tokens: 8,
        bonus_tokens: 1,
        favors: winner === BOT ? 4 : 2,
      },
    },
    earned: {
      [LOCAL_ID]: {
        goods: [],
        bonus: [
          { tier: 'BON_3', value: 3 },
          { tier: 'BON_4', value: 6 },
        ],
      },
      [BOT]: { goods: [], bonus: [{ tier: 'BON_4', value: 6 }] },
    },
    seals,
  }
}

function fixture(
  state: CentralYardState,
  currentPlayerId: string,
  extra: Partial<PreviewFixture<CentralYardState>> = {},
): PreviewFixture<CentralYardState> {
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

export function centralYardFixture(scenario: Scenario): PreviewFixture<CentralYardState> {
  switch (scenario) {
    case 'start': {
      const s = base(['GOOD_PHONE', 'GOOD_PILLS', 'GOOD_TEA', 'GOOD_CIGS'], 5)
      return fixture({ ...s, favors: { [LOCAL_ID]: 1, [BOT]: 0 } }, LOCAL_ID)
    }
    case 'mid':
    case 'myTurn':
      return fixture(mid(), LOCAL_ID)
    case 'opponentTurn': {
      const s = mid()
      return fixture(
        {
          ...s,
          last_action: {
            player_id: LOCAL_ID,
            action: 'exchange',
            slots: [1, 4],
            taken: ['GOOD_CLOTHES', 'GOOD_TEA'],
            given: ['UTIL_GUARD', 'UTIL_GUARD'],
          },
        },
        BOT,
      )
    }
    case 'sellBonus': {
      const s = mid()
      return fixture(
        {
          ...s,
          hands: {
            [LOCAL_ID]: [
              'GOOD_PHONE',
              'GOOD_CLOTHES',
              'GOOD_CLOTHES',
              'GOOD_CLOTHES',
              'GOOD_CLOTHES',
              'GOOD_TEA',
            ],
            [BOT]: [],
          },
          hand_counts: { [LOCAL_ID]: 6, [BOT]: 2 },
          discard: [...s.discard, 'GOOD_PILLS', 'GOOD_PILLS', 'GOOD_PILLS', 'GOOD_PILLS'],
          goods_tokens: { ...s.goods_tokens, GOOD_PILLS: [5] },
          bonus_counts: { BON_3: 7, BON_4: 5, BON_5: 5 },
          earned: {
            ...s.earned,
            [BOT]: {
              goods: [
                ...s.earned[BOT].goods,
                { good: 'GOOD_PILLS', value: 6 },
                { good: 'GOOD_PILLS', value: 6 },
                { good: 'GOOD_PILLS', value: 5 },
                { good: 'GOOD_PILLS', value: 5 },
              ],
              bonus: [{ tier: 'BON_4', value: null }],
            },
          },
          known_cards: { [LOCAL_ID]: ['GOOD_CLOTHES'], [BOT]: [] },
          last_action: {
            player_id: BOT,
            action: 'sell',
            good: 'GOOD_PILLS',
            count: 4,
            tokens: [6, 6, 5, 5],
            bonus_tier: 'BON_4',
          },
        },
        LOCAL_ID,
      )
    }
    case 'stalled': {
      // Both players have been swapping with the Market: 3 idle turns left.
      // Late in the round: two stacks and one bonus pile are already empty,
      // and nobody leads yard control.
      const s = mid()
      return fixture(
        {
          ...s,
          favors: { [LOCAL_ID]: 2, [BOT]: 2 },
          goods_tokens: { ...s.goods_tokens, GOOD_PHONE: [], GOOD_CIGS: [] },
          bonus_counts: { ...s.bonus_counts, BON_5: 0 },
          no_progress_turns: 17,
          last_action: {
            player_id: BOT,
            action: 'exchange',
            slots: [1, 4],
            taken: ['GOOD_CLOTHES', 'GOOD_TEA'],
            given: ['GOOD_CIGS', 'GOOD_CIGS'],
          },
        },
        LOCAL_ID,
      )
    }
    case 'fullHand': {
      // Seven cards, the tightest fan, with the longest names side by side.
      const hand = [
        'GOOD_PHONE',
        'GOOD_PILLS',
        'GOOD_SHIV',
        'GOOD_CIGS',
        'GOOD_CIGS',
        'GOOD_CLOTHES',
        'GOOD_TEA',
      ]
      const s = mid()
      return fixture(
        {
          ...s,
          hands: { [LOCAL_ID]: hand, [BOT]: [] },
          hand_counts: { [LOCAL_ID]: hand.length, [BOT]: 5 },
        },
        LOCAL_ID,
      )
    }
    case 'roundEnd': {
      const s = base(['GOOD_SHIV', 'GOOD_CLOTHES', 'GOOD_TEA', 'GOOD_CIGS'], 4)
      const seals = { [LOCAL_ID]: 1, [BOT]: 0 }
      return fixture(
        {
          ...s,
          round: 2,
          round_starter: BOT,
          seals,
          favors: { [LOCAL_ID]: 1, [BOT]: 1 },
          last_round: roundOneSummary(LOCAL_ID, 1, seals),
          rounds: [roundOneSummary(LOCAL_ID, 1, seals)],
          last_action: {
            player_id: LOCAL_ID,
            action: 'sell',
            good: 'GOOD_CIGS',
            count: 1,
            tokens: [1],
          },
        },
        BOT,
      )
    }
    case 'gameOver': {
      const s = mid()
      const seals = { [LOCAL_ID]: 2, [BOT]: 1 }
      const summary = roundOneSummary(LOCAL_ID, 3, seals)
      return fixture(
        {
          ...s,
          round: 3,
          phase: 'game_over',
          seals,
          winner_id: LOCAL_ID,
          last_round: summary,
          rounds: [roundOneSummary(LOCAL_ID, 1, { [LOCAL_ID]: 1, [BOT]: 0 }), summary],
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
// Tiny local reducer so preview moves animate. It mimics the engine closely
// enough to exercise flights; it is not a rules implementation.
// ---------------------------------------------------------------------------

const REFILL = ['GOOD_TEA', 'GOOD_CIGS', 'UTIL_GUARD', 'GOOD_PHONE', 'GOOD_CLOTHES', 'GOOD_PILLS']

function refill(s: CentralYardState): CentralYardState {
  let count = s.deck_count
  const market = s.market.map((c, i) => {
    if (c || count === 0) return c
    count--
    return REFILL[(count + i) % REFILL.length]
  })
  return { ...s, market, deck_count: count }
}

export function applyCentralYardMove(
  s: CentralYardState,
  playerId: string,
  payload: Record<string, unknown>,
): CentralYardState {
  const isLocal = playerId === LOCAL_ID
  const hand = [...(s.hands[playerId] ?? [])]
  const counts = { ...s.hand_counts }
  const favors = { ...s.favors }
  const market = [...s.market]
  const action = String(payload.action)
  const lastAction = { player_id: playerId, action } as NonNullable<CentralYardState['last_action']>

  if (action === 'take_good') {
    const slot = Number(payload.slot)
    const card = market[slot]
    market[slot] = ''
    if (isLocal) hand.push(card)
    counts[playerId] = (counts[playerId] ?? 0) + 1
    lastAction.taken = [card]
  } else if (action === 'take_guards') {
    const n = market.filter(c => c === 'UTIL_GUARD').length
    for (let i = 0; i < market.length; i++) if (market[i] === 'UTIL_GUARD') market[i] = ''
    favors[playerId] = (favors[playerId] ?? 0) + n
  } else if (action === 'exchange') {
    const slots = payload.take_slots as number[]
    const give = payload.give as string[]
    slots.forEach((slot, i) => {
      const taken = market[slot]
      const given = give[i]
      market[slot] = given
      if (given === 'UTIL_GUARD') favors[playerId] = (favors[playerId] ?? 0) - 1
      else if (isLocal) hand.splice(hand.indexOf(given), 1)
      if (isLocal) hand.push(taken)
    })
    counts[playerId] = isLocal ? hand.length : counts[playerId]
  } else if (action === 'sell') {
    const good = String(payload.good)
    const count = Number(payload.count)
    for (let i = 0; i < count; i++) if (isLocal) hand.splice(hand.indexOf(good), 1)
    counts[playerId] = Math.max(0, (counts[playerId] ?? 0) - count)
    const stack = [...(s.goods_tokens[good] ?? [])]
    const tokens = stack.splice(0, count)
    const earned = s.earned[playerId] ?? { goods: [], bonus: [] }
    const tier = count >= 5 ? 'BON_5' : count === 4 ? 'BON_4' : count === 3 ? 'BON_3' : null
    return {
      ...s,
      hands: { ...s.hands, [playerId]: isLocal ? hand.sort() : [] },
      hand_counts: counts,
      discard: [...s.discard, ...Array.from({ length: count }, () => good)],
      goods_tokens: { ...s.goods_tokens, [good]: stack },
      bonus_counts: tier
        ? { ...s.bonus_counts, [tier]: Math.max(0, (s.bonus_counts[tier] ?? 0) - 1) }
        : s.bonus_counts,
      earned: {
        ...s.earned,
        [playerId]: {
          goods: [...earned.goods, ...tokens.map(value => ({ good, value }))],
          bonus: tier ? [...earned.bonus, { tier, value: null }] : earned.bonus,
        },
      },
      last_action: { ...lastAction, good, count, tokens, bonus_tier: tier ?? undefined },
    }
  }

  return refill({
    ...s,
    hands: { ...s.hands, [playerId]: isLocal ? hand.sort() : [] },
    hand_counts: { ...counts, [playerId]: isLocal ? hand.length : counts[playerId] },
    favors,
    market,
    last_action: lastAction,
  })
}

/** The preview opponent: takes the guards if any, else the first good. */
export function centralYardOpponentMove(s: CentralYardState): Record<string, unknown> {
  if (s.market.includes('UTIL_GUARD')) return { action: 'take_guards' }
  const slot = s.market.findIndex(c => c && c !== 'UTIL_GUARD')
  return { action: 'take_good', slot: Math.max(0, slot) }
}
