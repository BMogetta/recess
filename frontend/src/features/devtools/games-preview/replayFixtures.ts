import type { RootAccessState, TicTacToeState } from '@/games/registry'
import type { Move } from '@/lib/schema-generated.zod'
import type { PreviewPlayer } from './fixtures'

// ---------------------------------------------------------------------------
// Fixture move histories for the replay preview. Each move carries the
// base64 GameData snapshot the server stores in `state_after`.
// ---------------------------------------------------------------------------

const ADA = 'p-ada'
const BOT = 'p-bot'

export const REPLAY_PLAYERS: PreviewPlayer[] = [
  { id: ADA, username: 'ada' },
  { id: BOT, username: 'sentinel', is_bot: true, bot_profile: 'hard' },
]

function encode(currentPlayerId: string, data: unknown): string {
  return btoa(JSON.stringify({ current_player_id: currentPlayerId, data }))
}

function toMoves(snapshots: { player: string; current: string; data: unknown }[]): Move[] {
  const start = Date.parse('2026-12-01T20:00:00Z')
  return snapshots.map((s, i) => ({
    id: `replay-move-${i + 1}`,
    session_id: 'replay-session',
    player_id: s.player,
    payload: {},
    move_number: i + 1,
    applied_at: new Date(start + (i + 1) * 7000).toISOString(),
    state_after: encode(s.current, s.data),
  }))
}

interface RaStep {
  player: string
  play: string
  /** Card the next player draws after this play. */
  draw: string
}

/**
 * A short two-player Root Access round. Stored snapshots are the full
 * (unfiltered) state, so hands are known; the deck stays hidden.
 */
export function rootAccessReplayMoves(): Move[] {
  let hands: Record<string, string[]> = { [ADA]: ['ping', 'firewall'], [BOT]: ['sniffer'] }
  const order: { player_id: string; card: string }[] = []
  let deck = 11
  const steps: RaStep[] = [
    { player: ADA, play: 'firewall', draw: 'reboot' },
    { player: BOT, play: 'sniffer', draw: 'swap' },
    { player: ADA, play: 'ping', draw: 'backdoor' },
    { player: BOT, play: 'backdoor', draw: 'debugger' },
    { player: ADA, play: 'swap', draw: 'buffer_overflow' },
    { player: BOT, play: 'buffer_overflow', draw: 'ping' },
  ]
  const snapshots = steps.map(step => {
    const next = step.player === ADA ? BOT : ADA
    const mine = [...hands[step.player]]
    mine.splice(mine.indexOf(step.play), 1)
    hands = { ...hands, [step.player]: mine, [next]: [...hands[next], step.draw] }
    order.push({ player_id: step.player, card: step.play })
    deck -= 1
    const piles: Record<string, string[]> = { [ADA]: [], [BOT]: [] }
    for (const o of order) piles[o.player_id].push(o.card)
    const data: RootAccessState = {
      round: 1,
      phase: 'playing',
      players: [ADA, BOT],
      tokens: { [ADA]: 1, [BOT]: 2 },
      eliminated: [],
      protected: step.play === 'firewall' ? [step.player] : [],
      backdoor_played_by: order.filter(o => o.card === 'backdoor').map(o => o.player_id),
      discard_piles: piles,
      discard_order: [...order],
      set_aside_visible: ['root', 'reboot', 'ping'],
      deck: Array.from({ length: deck }, () => ''),
      deck_count: deck,
      hands,
      hand_counts: { [ADA]: hands[ADA].length, [BOT]: hands[BOT].length },
      round_winner_id: null,
      game_winner_id: null,
    }
    return { player: step.player, current: next, data }
  })
  return toMoves(snapshots)
}

export function ticTacToeReplayMoves(): Move[] {
  const marks = { [ADA]: 'X', [BOT]: 'O' }
  const cells = [4, 0, 2, 1, 6]
  const board = Array.from({ length: 9 }, () => '')
  const snapshots = cells.map((cell, i) => {
    const player = i % 2 === 0 ? ADA : BOT
    board[cell] = marks[player]
    const data: TicTacToeState = { board: [...board], marks, players: [ADA, BOT] }
    return { player, current: player === ADA ? BOT : ADA, data }
  })
  return toMoves(snapshots)
}
