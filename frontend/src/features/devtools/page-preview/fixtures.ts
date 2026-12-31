import type {
  AllowedEmail,
  AuditLog,
  BotProfile,
  DirectMessage,
  DmConversation,
  Feedback,
  FriendGame,
  FriendshipView,
  GameInfo,
  GameSession,
  GetRatingHistoryResponse,
  GetRoomMessagesResponse,
  GetRoomResponse,
  Gif,
  LeaderboardEntry,
  ListAchievementDefinitionsResponse,
  ListDeadLettersResponse,
  ListNotificationsResponse,
  ListPlayerGameStatsResponse,
  ListPlayerMatchesResponse,
  Player,
  PlayerAchievement,
  PlayerProfile,
  PlayerReport,
  PlayerStats,
  SearchGifsResponse,
  SystemStats,
} from '@/lib/schema-generated.zod'
import { defaultAvatarSpec } from '@/ui/avatar'

// ---------------------------------------------------------------------------
// Static API fixtures for the dev page preview. Shapes follow the generated
// Zod schemas (a test parses them), so pages render exactly as with a server.
// ---------------------------------------------------------------------------

const T0 = Date.parse('2026-12-20T18:00:00Z')
const at = (minutesAgo: number) => new Date(T0 - minutesAgo * 60_000).toISOString()
/** Relative to the real clock, for "x minutes ago" style labels. */
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString()

export const ME: Player = {
  id: 'p-you',
  username: 'mogwai',
  role: 'owner',
  is_bot: false,
  created_at: at(60 * 24 * 200),
}

const PEOPLE = [
  { id: 'p-ada', username: 'ada' },
  { id: 'p-lin', username: 'lin' },
  { id: 'p-kofi', username: 'kofi' },
  { id: 'p-iris', username: 'iris' },
  { id: 'p-tomas', username: 'tomas' },
  { id: 'p-yuki', username: 'yuki' },
]

export const GAMES: GameInfo[] = [
  {
    id: 'rootaccess',
    name: 'Root Access',
    min_players: 2,
    max_players: 4,
    settings: [
      {
        key: 'turn_timeout',
        label: 'Turn timer',
        type: 'select',
        default: '60',
        options: [
          { value: '30', label: '30s' },
          { value: '60', label: '60s' },
          { value: '120', label: '2 min' },
        ],
      },
      { key: 'tokens_to_win', label: 'Tokens to win', type: 'int', default: '7', min: 3, max: 9 },
    ],
  },
  { id: 'centralyard', name: 'Central Yard', min_players: 2, max_players: 2, settings: [] },
  { id: 'borderwatch', name: 'Borderwatch', min_players: 2, max_players: 2, settings: [] },
  {
    id: 'containmentprotocol',
    name: 'Containment Protocol',
    min_players: 2,
    max_players: 5,
    settings: [],
    cooperative: true,
  },
  { id: 'tictactoe', name: 'TicTacToe', min_players: 2, max_players: 2, settings: [] },
]

function roomPlayer(
  p: { id: string; username: string },
  seat: number,
  extra: Partial<GetRoomResponse['players'][number]> = {},
): GetRoomResponse['players'][number] {
  return {
    id: p.id,
    username: p.username,
    role: 'player',
    is_bot: false,
    created_at: at(60 * 24 * 30),
    seat,
    joined_at: at(10 - seat),
    ...extra,
  }
}

// Measured strength as the bot benchmark reports it (aggressive is not
// benchmarked, so it has none).
const BOT_STRENGTH: Record<string, BotProfile['strength']> = {
  easy: {
    rootaccess: { rating: 257, low: 132, high: 403 },
    tictactoe: { rating: 1042, low: 913, high: 1191 },
  },
  medium: {
    rootaccess: { rating: 271, low: 148, high: 409 },
    tictactoe: { rating: 1217, low: 1075, high: 1383 },
  },
  hard: {
    rootaccess: { rating: 327, low: 205, high: 466 },
    tictactoe: { rating: 1250, low: 1109, high: 1407 },
  },
}

export const BOT_PROFILES: BotProfile[] = (['easy', 'medium', 'hard', 'aggressive'] as const).map(
  (name, i) => ({
    name,
    iterations: 200 * (i + 1),
    determinizations: 8,
    exploration_c: 1.4,
    aggressiveness: name === 'aggressive' ? 0.9 : 0.5,
    risk_aversion: 0.5,
    strength: BOT_STRENGTH[name],
  }),
)

export const ROOM_ID = 'room-preview'

export const ROOM: GetRoomResponse = {
  room: {
    id: ROOM_ID,
    code: 'KX7P2Q',
    game_id: 'rootaccess',
    owner_id: ME.id,
    status: 'waiting',
    max_players: 4,
    turn_timeout_secs: 60,
    created_at: at(12),
    updated_at: at(2),
  },
  players: [
    roomPlayer({ id: ME.id, username: ME.username }, 0, { role: 'owner' }),
    roomPlayer(PEOPLE[0], 1),
    roomPlayer({ id: 'p-bot', username: 'sentinel' }, 2, { is_bot: true, bot_profile: 'hard' }),
  ],
  settings: { turn_timeout: '60', tokens_to_win: '7' },
}

/** Room states the dev preview can show, picked with the preview's Room control. */
export const ROOM_SCENARIOS = [
  'host',
  'guest',
  'private',
  'alone',
  'full',
  'five',
  'spectator',
  'solo',
] as const
export type RoomScenario = (typeof ROOM_SCENARIOS)[number]

const roomScenarios: Record<RoomScenario, () => GetRoomResponse> = {
  host: () => ROOM,
  guest: () => ({
    ...ROOM,
    room: { ...ROOM.room, owner_id: PEOPLE[0].id },
    players: [
      roomPlayer(PEOPLE[0], 0, { role: 'owner' }),
      roomPlayer({ id: ME.id, username: ME.username }, 1),
      roomPlayer({ id: 'p-bot', username: 'sentinel' }, 2, { is_bot: true, bot_profile: 'hard' }),
    ],
  }),
  private: () => ({ ...ROOM, settings: { ...ROOM.settings, room_visibility: 'private' } }),
  alone: () => ({ ...ROOM, players: [ROOM.players[0]] }),
  full: () => ({
    room: { ...ROOM.room, game_id: 'tictactoe', max_players: 2 },
    players: [
      ROOM.players[0],
      roomPlayer({ id: 'p-bot', username: 'sentinel' }, 1, { is_bot: true, bot_profile: 'easy' }),
    ],
    settings: {},
  }),
  five: () => ({
    room: { ...ROOM.room, game_id: 'containmentprotocol', max_players: 5 },
    players: [
      ROOM.players[0],
      roomPlayer(PEOPLE[0], 1),
      roomPlayer({ id: 'p-longname', username: 'theverylongusername_42' }, 2),
      roomPlayer({ id: 'p-bot', username: 'sentinel' }, 3, { is_bot: true, bot_profile: 'medium' }),
    ],
    settings: {},
  }),
  spectator: () => ({
    ...ROOM,
    room: { ...ROOM.room, owner_id: PEOPLE[0].id },
    players: [roomPlayer(PEOPLE[0], 0, { role: 'owner' }), roomPlayer(PEOPLE[2], 1)],
  }),
  // A solo room as game-server creates it: one seat, private, no spectators.
  solo: () => ({
    room: { ...ROOM.room, max_players: 1 },
    players: [ROOM.players[0]],
    settings: {
      ...ROOM.settings,
      room_visibility: 'private',
      allow_spectators: 'no',
      first_mover_policy: 'random',
      first_mover_seat: '0',
      rematch_first_mover_policy: 'random',
    },
  }),
}

let roomScenario: RoomScenario = 'host'

export function setRoomScenario(scenario: RoomScenario) {
  roomScenario = scenario
}

/** Lobby states the dev preview can show, picked with the preview's Lobby control. */
export const LOBBY_SCENARIOS = ['default', 'solo'] as const
export type LobbyScenario = (typeof LOBBY_SCENARIOS)[number]

let lobbyScenario: LobbyScenario = 'default'

export function setLobbyScenario(scenario: LobbyScenario) {
  lobbyScenario = scenario
}

// The platform settings GET /games adds to every game, as game-server's
// engine.DefaultLobbySettings declares them.
const PLATFORM_SETTINGS: GameInfo['settings'] = [
  {
    key: 'room_visibility',
    label: 'Visibility',
    description:
      'Public rooms appear in the lobby list. Private rooms are hidden, only joinable by code.',
    type: 'select',
    default: 'public',
    options: [
      { value: 'public', label: 'Public' },
      { value: 'private', label: 'Private' },
    ],
  },
  {
    key: 'allow_spectators',
    label: 'Spectators',
    description: 'Allow other players to watch the game without participating.',
    type: 'select',
    default: 'no',
    options: [
      { value: 'no', label: 'Not allowed' },
      { value: 'yes', label: 'Allowed' },
    ],
  },
  {
    key: 'first_mover_policy',
    label: 'First move',
    type: 'select',
    default: 'random',
    options: [
      { value: 'random', label: 'Random' },
      { value: 'fixed', label: 'Fixed seat' },
    ],
  },
  {
    key: 'rematch_first_mover_policy',
    label: 'Rematch first move',
    type: 'select',
    default: 'random',
    options: [
      { value: 'random', label: 'Random' },
      { value: 'winner_first', label: 'Winner goes first' },
    ],
  },
]

/** The solo lobby has no game in progress, so its create actions are enabled. */
export function currentActiveSessions(): GameSession[] {
  return lobbyScenario === 'solo' ? [] : ACTIVE_SESSIONS
}

/**
 * The game list the mock server answers with. No production game offers solo
 * play yet, so the solo scenarios mark Root Access as solo-capable (with the
 * platform settings a solo room relabels or hides) to show the solo UI.
 */
export function currentGames(): GameInfo[] {
  if (lobbyScenario !== 'solo' && roomScenario !== 'solo') return GAMES
  return GAMES.map(g =>
    g.id === 'rootaccess'
      ? { ...g, solo: true, settings: [...PLATFORM_SETTINGS, ...g.settings] }
      : g,
  )
}

/** The room the mock server answers with, per the selected scenario. */
export function currentRoom(): GetRoomResponse {
  return roomScenarios[roomScenario]()
}

export const ROOMS: { items: GetRoomResponse[]; total: number } = {
  items: [
    ROOM,
    {
      room: {
        ...ROOM.room,
        id: 'room-2',
        code: 'B4N9TT',
        owner_id: 'p-lin',
        game_id: 'tictactoe',
        max_players: 2,
      },
      players: [roomPlayer(PEOPLE[1], 0, { role: 'owner' })],
      settings: {},
    },
    {
      room: { ...ROOM.room, id: 'room-3', code: 'ZQ81LM', owner_id: 'p-kofi', max_players: 3 },
      players: [roomPlayer(PEOPLE[2], 0, { role: 'owner' }), roomPlayer(PEOPLE[3], 1)],
      settings: { turn_timeout: '120' },
    },
  ],
  total: 3,
}

// The newest page of a longer chat, so the preview shows the load earlier control.
export const ROOM_MESSAGES: GetRoomMessagesResponse = {
  items: [
    ['p-ada', 'gl hf everyone'],
    [ME.id, 'ready when you are'],
    ['p-ada', 'adding a bot to make it three?'],
    [ME.id, 'already did, sentinel on hard'],
  ].map(([player_id, content], i) => ({
    message_id: `msg-${i}`,
    room_id: ROOM_ID,
    player_id,
    content,
    reported: false,
    hidden: false,
    timestamp: ago(8 - i),
  })),
  total: 64,
  has_more: true,
}
ROOM_MESSAGES.items.push({
  message_id: 'msg-gif',
  room_id: ROOM_ID,
  player_id: 'p-ada',
  content: '',
  gif: previewGif('pv1', 'High five', 200, 150),
  reported: false,
  hidden: false,
  timestamp: ago(3),
})

/**
 * Stand-in GIFs drawn as inline SVG, so the preview never loads GIPHY's
 * CDN. The animated one pulses; the still one is its first frame.
 */
function previewGif(id: string, title: string, hue: number, height: number): Gif {
  const svg = (animated: boolean) =>
    `data:image/svg+xml,${encodeURIComponent(
      `<svg xmlns='http://www.w3.org/2000/svg' width='200' height='${height}'>` +
        `<rect width='200' height='${height}' fill='hsl(${hue} 45% 32%)'/>` +
        `<circle cx='100' cy='${height / 2}' r='${height / 4}' fill='hsl(${hue} 70% 70%)'>` +
        (animated
          ? `<animate attributeName='r' values='${height / 6};${height / 3};${height / 6}' dur='1.2s' repeatCount='indefinite'/>`
          : '') +
        '</circle></svg>',
    )}`
  return { id, title, url: svg(true), still_url: svg(false), width: 200, height }
}

export const GIF_RESULTS: SearchGifsResponse = {
  items: [
    previewGif('pv1', 'High five', 200, 150),
    previewGif('pv2', 'Happy dance', 330, 112),
    previewGif('pv3', 'Mind blown', 30, 200),
    previewGif('pv4', 'Good game', 140, 150),
    previewGif('pv5', 'Thinking', 260, 120),
    previewGif('pv6', 'Victory', 50, 160),
  ],
  next_offset: 24,
}

export const LEADERBOARD: LeaderboardEntry[] = [
  ['p-ada', 'ada', 1842, 212],
  ['p-bot', 'sentinel', 1790, 980],
  [ME.id, ME.username, 1655, 143],
  ['p-lin', 'lin', 1601, 88],
  ['p-kofi', 'kofi', 1544, 61],
  ['p-iris', 'iris', 1490, 40],
  ['p-tomas', 'tomas', 1422, 33],
  ['p-yuki', 'yuki', 1380, 17],
].map(([player_id, username, rating, games], i) => ({
  rank: i + 1,
  player_id: String(player_id),
  username: String(username),
  is_bot: player_id === 'p-bot',
  ...(player_id === 'p-bot' ? { bot_profile: 'hard' as const } : {}),
  display_rating: Number(rating),
  games_played: Number(games),
  // A plausible split: about half won, a tenth drawn.
  wins: Math.round(Number(games) * 0.5),
  draws: Math.round(Number(games) * 0.1),
  losses: Number(games) - Math.round(Number(games) * 0.5) - Math.round(Number(games) * 0.1),
}))

export const ACTIVE_SESSIONS: GameSession[] = [
  {
    id: 'session-live',
    room_id: 'room-3',
    game_id: 'rootaccess',
    mode: 'casual',
    move_count: 14,
    suspend_count: 0,
    ready_players: [ME.id, 'p-kofi'],
    turn_timeout_secs: 60,
    last_move_at: ago(1),
    started_at: ago(9),
  },
]

export const NOTIFICATIONS: ListNotificationsResponse = {
  items: [
    {
      id: 'n-1',
      player_id: ME.id,
      type: 'room_invitation',
      payload: {
        room_id: 'room-3',
        room_code: 'ZQ81LM',
        from_player_id: 'p-kofi',
        from_username: 'kofi',
      },
      action_expires_at: new Date(Date.now() + 10 * 60_000).toISOString(),
      created_at: ago(2),
    },
    {
      id: 'n-2',
      player_id: ME.id,
      type: 'friend_request',
      payload: { from_player_id: 'p-yuki', from_username: 'yuki' },
      created_at: ago(25),
    },
    {
      id: 'n-3',
      player_id: ME.id,
      type: 'ban_issued',
      payload: {
        reason: 'decline_threshold',
        expires_at: new Date(Date.now() + 15 * 60_000).toISOString(),
      },
      created_at: ago(60 * 3),
    },
    {
      id: 'n-4',
      player_id: ME.id,
      type: 'friend_request_accepted',
      payload: { from_player_id: 'p-iris', from_username: 'iris' },
      read_at: ago(60 * 20),
      created_at: ago(60 * 26),
    },
  ],
  total: 4,
}

export const FRIENDS: FriendshipView[] = PEOPLE.slice(0, 5).map((p, i) => ({
  friend_id: p.id,
  friend_username: p.username,
  friend_avatar: defaultAvatarSpec(p.id),
  status: 'accepted',
  created_at: at(60 * 24 * (40 - i)),
}))

export const FRIENDS_PENDING: FriendshipView[] = [
  {
    friend_id: 'p-yuki',
    friend_username: 'yuki',
    friend_avatar: defaultAvatarSpec('p-yuki'),
    status: 'pending',
    created_at: ago(25),
  },
]

export const PRESENCE: Record<string, boolean> = {
  'p-ada': true,
  'p-lin': true,
  'p-kofi': false,
  'p-iris': true,
  'p-tomas': false,
}

/** ada plays a watchable Borderwatch game; iris a ranked one (no room id). */
export const FRIEND_GAMES: FriendGame[] = [
  { player_id: 'p-ada', game_id: 'borderwatch', watchable: true, room_id: ROOM_ID },
  { player_id: 'p-iris', game_id: 'rootaccess', watchable: false },
]

export const DM_CONVERSATIONS: DmConversation[] = [
  {
    other_player_id: 'p-ada',
    other_username: 'ada',
    last_message: '',
    last_message_gif: true,
    last_message_at: ago(4),
    unread_count: 2,
  },
  {
    other_player_id: 'p-lin',
    other_username: 'lin',
    last_message: 'nice swap play',
    last_message_gif: false,
    last_message_at: ago(60 * 5),
    unread_count: 0,
  },
  {
    other_player_id: 'p-kofi',
    other_username: 'kofi',
    last_message: 'see you in the lobby',
    last_message_gif: false,
    last_message_at: ago(60 * 30),
    unread_count: 0,
  },
]

const DM_HISTORY: DirectMessage[] = [
  ['p-ada', 'that firewall at the end was brutal'],
  [ME.id, 'had to, you were one token away'],
  ['p-ada', 'fair'],
  ['p-ada', 'rematch tonight?'],
].map(([sender, content], i) => ({
  message_id: `dm-${i}`,
  sender_id: sender,
  receiver_id: sender === ME.id ? 'p-ada' : ME.id,
  content,
  reported: false,
  hidden: false,
  ...(sender === ME.id || i < 2 ? { read_at: ago(10) } : {}),
  timestamp: ago(12 - i * 2),
}))
DM_HISTORY.push({
  message_id: 'dm-gif',
  sender_id: 'p-ada',
  receiver_id: ME.id,
  content: '',
  gif: previewGif('pv2', 'Happy dance', 330, 112),
  reported: false,
  hidden: false,
  timestamp: ago(3),
})

// Older small talk before DM_HISTORY, so the conversation is longer than a
// history page and the preview shows "load earlier".
const DM_EARLIER: DirectMessage[] = Array.from({ length: 56 }, (_, i) => {
  const mine = i % 2 === 1
  return {
    message_id: `dm-old-${String(i).padStart(2, '0')}`,
    sender_id: mine ? ME.id : 'p-ada',
    receiver_id: mine ? 'p-ada' : ME.id,
    content: `earlier message ${i + 1}`,
    reported: false,
    hidden: false,
    read_at: ago(120),
    timestamp: ago(200 - i * 2),
  }
})

/** A DM history page, honouring the `before` and `limit` query parameters. */
export function dmHistoryPage(path: string): DirectMessage[] {
  const query = new URL(path, 'http://preview').searchParams
  const all = [...DM_EARLIER, ...DM_HISTORY]
  const limit = Number(query.get('limit') ?? 50)
  const before = query.get('before')
  const end = before ? all.findIndex(m => m.message_id === before) : all.length
  if (end < 0) return []
  return all.slice(Math.max(0, end - limit), end)
}

export const GAME_STATS: ListPlayerGameStatsResponse = {
  player_id: ME.id,
  games: [
    {
      game_id: 'rootaccess',
      games_played: 102,
      wins: 58,
      losses: 31,
      draws: 5,
      forfeits: 2,
      cooperative: 0,
      solo: 6,
      best_solo_score: 48,
      win_rate: 58 / 96,
      current_streak: 4,
      best_streak: 9,
    },
    {
      game_id: 'tictactoe',
      games_played: 41,
      wins: 20,
      losses: 17,
      draws: 2,
      forfeits: 2,
      cooperative: 0,
      solo: 0,
      win_rate: 20 / 41,
      current_streak: 0,
      best_streak: 5,
    },
    {
      game_id: 'containmentprotocol',
      games_played: 6,
      wins: 0,
      losses: 0,
      draws: 0,
      forfeits: 0,
      cooperative: 6,
      solo: 0,
      current_streak: 0,
      best_streak: 0,
    },
  ],
}

/** Rating after each of the last 24 ranked games, a slow climb with dips. */
export const RATING_HISTORY: GetRatingHistoryResponse = (() => {
  const steps = [
    12, 9, -14, 11, 8, 7, -10, -9, 13, 10, 6, -12, 9, 8, 7, 6, -11, 10, 9, -8, 7, 6, 5, 9,
  ]
  let rating = 1532
  const points = steps.map((step, i) => {
    rating += step
    return {
      session_id: `00000000-0000-4000-8000-${String(i + 1).padStart(12, '0')}`,
      created_at: at(60 * 24 * (steps.length - i)),
      rating,
    }
  })
  return { player_id: ME.id, game_id: 'rootaccess', start_rating: 1532, points, total: 61 }
})()

export const STATS: PlayerStats = {
  player_id: ME.id,
  total_games: 149,
  wins: 81,
  losses: 52,
  draws: 7,
  forfeits: 3,
}

export const PROFILE: PlayerProfile = {
  player_id: ME.id,
  username: ME.username,
  avatar: defaultAvatarSpec(ME.id),
  display_name: 'Bruno M.',
  pronouns: 'he/him',
  favorite_game: 'rootaccess',
  banner_color: 'sheet-tint-blue',
  is_bot: false,
  bio: 'Plays Root Access late at night. Always holds the firewall.',
  country: 'AR',
  updated_at: at(60 * 24 * 3),
}

/** A solo run the player surrendered: no opponent, a team defeat. */
const SOLO_MATCH: ListPlayerMatchesResponse['matches'][number] = {
  id: 'match-solo',
  session_id: 'session-solo',
  game_id: 'rootaccess',
  outcome: 'forfeit',
  ended_by: 'forfeit',
  duration_secs: 540,
  created_at: at(1),
  solo: true,
  team: { outcome: 'defeat', score: 31, max_score: 60 },
}

export const MATCHES: ListPlayerMatchesResponse = {
  matches: [
    SOLO_MATCH,
    ...(
      [
        ['win', 'win', 'p-ada', 'ada', 640],
        ['loss', 'win', 'p-bot', 'sentinel', 410],
        ['win', 'forfeit', 'p-lin', 'lin', 220],
        ['draw', 'draw', 'p-kofi', 'kofi', 95],
        ['win', 'timeout', 'p-iris', 'iris', 300],
        ['loss', 'win', 'p-ada', 'ada', 720],
      ] as const
    ).map(([outcome, ended_by, opponent_id, opponent_username, duration], i) => ({
      id: `match-${i}`,
      session_id: `session-${i}`,
      game_id: i % 3 === 2 ? 'tictactoe' : 'rootaccess',
      outcome,
      ended_by,
      duration_secs: duration,
      created_at: at(60 * (i * 7 + 2)),
      opponent_id,
      opponent_username,
      ...(opponent_id === 'p-bot'
        ? { opponent_is_bot: true, opponent_bot_profile: 'hard' as const }
        : {}),
    })),
  ],
  total: 7,
}

export const ACHIEVEMENT_DEFINITIONS: ListAchievementDefinitionsResponse = {
  definitions: (
    [
      ['games_played', 'tiered', [1, 10, 50, 100, 500]],
      ['games_won', 'tiered', [1, 10, 50, 100]],
      ['win_streak', 'tiered', [3, 5, 10]],
      ['first_draw', 'flat', [1]],
      ['ttt_perfect_game', 'flat', [1]],
      ['ttt_games_played', 'tiered', [1, 10, 50]],
    ] as const
  ).map(([key, type, thresholds]) => ({
    key,
    name_key: `achievements.${key}.name`,
    game_id: key.startsWith('ttt_') ? 'tictactoe' : '',
    type,
    tiers: thresholds.map((threshold, i) => ({
      threshold,
      name_key: `achievements.${key}.tiers.${i + 1}.name`,
      description_key: `achievements.${key}.tiers.${i + 1}.description`,
    })),
  })),
}

export const ACHIEVEMENTS: PlayerAchievement[] = [
  ['games_played', 4, 143],
  ['games_won', 3, 81],
  ['win_streak', 1, 4],
  ['first_draw', 1, 1],
].map(([achievement_key, tier, progress], i) => ({
  id: `ach-${i}`,
  player_id: ME.id,
  achievement_key: String(achievement_key),
  tier: Number(tier),
  progress: Number(progress),
  unlocked_at: at(60 * 24 * (i + 1)),
}))

export const ADMIN_STATS: SystemStats = {
  online_players: 37,
  active_rooms: 9,
  active_sessions: 6,
  total_players: 1284,
  total_sessions_today: 212,
}

export const ADMIN_PLAYERS: Player[] = [
  ME,
  ...PEOPLE.map((p, i) => ({
    id: p.id,
    username: p.username,
    role: (i === 0 ? 'manager' : 'player') as Player['role'],
    is_bot: false,
    created_at: at(60 * 24 * (90 - i * 9)),
  })),
]

export const ALLOWED_EMAILS: AllowedEmail[] = [
  { email: 'ada@example.com', role: 'manager', note: 'moderator', created_at: at(60 * 24 * 60) },
  { email: 'lin@example.com', role: 'player', created_at: at(60 * 24 * 20) },
  {
    email: 'guest@example.com',
    role: 'player',
    expires_at: new Date(Date.now() + 86_400_000 * 5).toISOString(),
    created_at: at(60 * 24 * 2),
  },
]

export const REPORTS: PlayerReport[] = [
  {
    id: 'rep-1',
    reporter_id: 'p-ada',
    reported_id: 'p-tomas',
    reason: 'spam in room chat',
    context: { room_id: 'room-2' },
    status: 'pending',
    created_at: ago(90),
  },
]

export const FEEDBACK: Feedback[] = (
  [
    [
      'bug',
      'new',
      'The board stopped updating after my phone went to sleep and came back. I had to reload the page to see the last two moves.',
      '/game/$sessionId',
      true,
    ],
    [
      'suggestion',
      'new',
      'A rematch button on the end-of-game summary would save a trip back to the lobby.',
      '/rooms/$roomId',
      false,
    ],
    ['other', 'seen', 'Love the new card art in Borderwatch.', '/', false],
    ['bug', 'closed', 'The friends panel covered the chat input on a small phone.', '/', true],
  ] as const
).map(([category, status, description, route, has_screenshot], i) => ({
  id: `fb-${i + 1}`,
  player_id: PEOPLE[i % PEOPLE.length].id,
  category,
  description,
  app_version: '1.8.2',
  route,
  has_screenshot,
  status,
  created_at: at(60 * (i * 7 + 2)),
  updated_at: at(60 * (i * 7 + 2)),
}))

export const AUDIT_LOGS: AuditLog[] = (
  [
    [
      'user-service',
      'role_changed',
      'player',
      'p-ada',
      'Runs the weekly tournaments',
      { new_role: 'manager', old_role: 'player' },
    ],
    [
      'user-service',
      'ban_issued',
      'player',
      'p-spammer',
      'Spam in room chat after two warnings',
      { expires_at: null },
    ],
    [
      'user-service',
      'broadcast_sent',
      'broadcast',
      'all',
      undefined,
      { type: 'info', delivery: 'delivered' },
    ],
    [
      'game-server',
      'session_force_closed',
      'session',
      's-stuck',
      'Stuck game, both players asked',
      { mode: 'casual' },
    ],
  ] as const
).map(([service, action, target_type, target_id, reason, details], i) => ({
  id: `audit-${i}`,
  actor_id: ME.id,
  action,
  target_type,
  target_id,
  reason,
  service,
  details,
  created_at: at(60 * (i * 5 + 1)),
}))

export const DEAD_LETTERS: ListDeadLettersResponse = {
  services: [
    {
      service: 'user-service',
      available: true,
      sources: [
        { kind: 'stream', name: 'game.session.finished' },
        { kind: 'task', name: 'user' },
      ],
      dead_letters: [
        {
          kind: 'stream',
          source: 'game.session.finished',
          id: '1767091200000-0',
          type: 'game.session.finished',
          error: 'record achievements: context deadline exceeded',
          attempts: 5,
          failed_at: ago(12),
          payload:
            '{"event_id":"7f1c2e9a-3b4d-4c5e-8f60-1a2b3c4d5e6f","session_id":"s-41","game_id":"tictactoe","winner_id":"p-ada"}',
        },
        {
          kind: 'task',
          source: 'user',
          id: 'b6d1f0a4-2c3e-4a5b-9c8d-7e6f5a4b3c2d',
          type: 'audit:record',
          error: 'insert audit log: connection refused',
          attempts: 25,
          failed_at: ago(180),
          payload: '{"event_id":"e-2","action":"message_hidden","service":"chat-service"}',
        },
      ],
    },
    {
      service: 'match-service',
      available: true,
      sources: [
        { kind: 'stream', name: 'player.banned' },
        { kind: 'stream', name: 'game.session.finished' },
        { kind: 'task', name: 'match' },
      ],
      dead_letters: [],
    },
    { service: 'notification-service', available: false, sources: [], dead_letters: [] },
  ],
}
