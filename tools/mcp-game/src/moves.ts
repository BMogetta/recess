// Per-game move reference for the describe_moves tool. The payload shapes
// mirror the parseAction comments of each engine under
// services/game-server/games; the rules come from docs/games at call time,
// so they stay as current as the docs. server.test.ts checks every game in
// shared/schemas/defs/game_id.json has an entry here and that each rules
// section and state schema exists.

import { existsSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'

export type GameMoves = {
  // docs/games file whose "## 5. Legal actions" section holds the rules.
  doc?: string
  // shared/schemas/defs file that describes the state get_session returns.
  stateSchema?: string
  // Whether the game has simultaneous phases (get_session answers a phase).
  simultaneous: boolean
  payloads: string[]
  notes: string[]
}

export const GAME_MOVES: Record<string, GameMoves> = {
  borderwatch: {
    doc: 'docs/games/borderwatch.md',
    stateSchema: 'shared/schemas/defs/borderwatch_state.json',
    simultaneous: false,
    payloads: [
      '{"action":"claim","post":3}',
      '{"action":"play","card":"CRIMSON_5","post":3}  (troop, wild or terrain)',
      '{"action":"play","card":"ORD_SCOUT"}',
      '{"action":"play","card":"ORD_REDEPLOY","post":2,"target":"CRIMSON_5","to_post":4}  (to_post -1 discards)',
      '{"action":"play","card":"ORD_AMBUSH","post":2,"target":"SAPPHIRE_9"}',
      '{"action":"play","card":"ORD_DEFECTOR","post":2,"target":"SAPPHIRE_9","to_post":5}',
      '{"action":"pass"}',
      '{"action":"draw","deck":"troop"}  (or "order")',
      '{"action":"scout_draw","deck":"order"}',
      '{"action":"scout_return","cards":["AMBER_2","ORD_TRENCH"]}  (cards[0] ends on top)',
    ],
    notes: [
      'Posts are 0-based: post 0 is Border Post 1.',
      'A turn is several moves: any number of claims, then one play (or a pass), then the draw. The draw is automatic when only one deck has cards.',
    ],
  },
  bureaucracy: {
    doc: 'docs/games/bureaucracy.md',
    stateSchema: 'shared/schemas/defs/bureaucracy_state.json',
    simultaneous: false,
    payloads: [
      '{"action":"offer","card_id":17,"to":"<player id>","declared":"tax_audit"}',
      '{"action":"judge","verdict":"true"}  (or "false")',
      '{"action":"look"}',
      '{"action":"pass_on","to":"<player id>","declared":"subpoena"}',
    ],
    notes: ['card_id identifies one physical card (0 to 63).'],
  },
  centralyard: {
    doc: 'docs/games/central-yard.md',
    stateSchema: 'shared/schemas/defs/centralyard_state.json',
    simultaneous: false,
    payloads: [
      '{"action":"take_good","slot":3}',
      '{"action":"exchange","take_slots":[0,4],"give":["UTIL_GUARD","GOOD_TEA"]}',
      '{"action":"take_guards"}',
      '{"action":"sell","good":"GOOD_TEA","count":3}',
    ],
    notes: ['Market slots are 0-based.'],
  },
  containmentprotocol: {
    doc: 'docs/games/containment-protocol.md',
    stateSchema: 'shared/schemas/defs/containmentprotocol_state.json',
    simultaneous: false,
    payloads: [
      '{"action":"clue","target":"<player id>","color":"RED"}',
      '{"action":"clue","target":"<player id>","value":3}',
      '{"action":"play","card_id":12}',
      '{"action":"discard","card_id":12}',
    ],
    notes: ['A clue names either a color or a value (1 to 5), never both, and must point out at least one card.'],
  },
  forgedprovenance: {
    doc: 'docs/games/forged-provenance.md',
    stateSchema: 'shared/schemas/defs/forgedprovenance_state.json',
    simultaneous: true,
    payloads: [
      '{"action":"place","tile":"relic"}  (or "forgery"; the opening, simultaneous)',
      '{"action":"add","tile":"forgery"}',
      '{"action":"bid","amount":2}',
      '{"action":"pass"}',
      '{"action":"reveal","owner":"<player id>"}',
      '{"action":"discard","tile":"relic"}',
      '{"action":"choose_starter","player":"<player id>"}',
    ],
    notes: [
      'The opening is a simultaneous phase: every live dealer places at once. Read phase.phase_id from get_session and pass it as apply_move phase.',
    ],
  },
  rootaccess: {
    doc: 'docs/games/root-access.md',
    stateSchema: 'shared/schemas/defs/rootaccess_state.json',
    simultaneous: false,
    payloads: [
      '{"card":"ping","target_player_id":"<player id>","guess":"root"}',
      '{"card":"firewall"}',
      '{"card":"reboot","target_player_id":"<player id>"}  (empty target means yourself)',
      '{"card":"debugger_resolve","keep":"root","return":["ping","swap"]}  (after a Debugger, from state debugger_choices)',
    ],
    notes: ['A target is mandatory while a valid one exists; ping also needs a guess (any card but ping).'],
  },
  tictactoe: {
    simultaneous: false,
    payloads: ['{"cell":4}  (0 to 8, row by row from the top left)'],
    notes: ['The cell must be empty.'],
  },
}

// Moves only the turn timer sends.
const TIMER_ONLY =
  'Timeout moves (action "timeout", Root Access card "penalty_lose", TicTacToe "timeout_action") belong to the turn timer: never send them.'

const SIMULTANEOUS =
  'In a simultaneous phase get_session answers phase { phase_id, players, committed, pending }. Every pending player commits one move with apply_move and phase = phase.phase_id; a commit is final, and the moves are revealed together when the last player commits.'

// The repo root: the cwd when Claude Code spawns the server from the repo,
// else three levels above this file.
export function findRepoRoot(): string {
  for (const candidate of [process.cwd(), resolve(import.meta.dirname, '../../..')]) {
    if (existsSync(join(candidate, 'docs', 'games'))) return candidate
  }
  return process.cwd()
}

// The body of a markdown section, from its heading to the next heading of
// the same level.
export function markdownSection(markdown: string, heading: RegExp): string | undefined {
  const lines = markdown.split('\n')
  const start = lines.findIndex(l => heading.test(l))
  if (start < 0) return undefined
  const level = /^#+/.exec(lines[start])?.[0].length ?? 2
  const end = lines.findIndex((l, i) => i > start && new RegExp(`^#{1,${level}} `).test(l))
  return lines
    .slice(start + 1, end < 0 ? undefined : end)
    .join('\n')
    .replace(/\n-{3,}\s*$/, '')
    .trim()
}

export type MoveDescription = {
  game_id: string
  payloads: string[]
  notes: string[]
  rules?: string
  rules_source?: string
  state_schema_path?: string
  state_schema?: unknown
}

export function describeMoves(
  gameId: string,
  opts: { repoRoot?: string; includeStateSchema?: boolean } = {},
): MoveDescription {
  const moves = GAME_MOVES[gameId]
  if (!moves) {
    throw new Error(`No move reference for "${gameId}". Known games: ${Object.keys(GAME_MOVES).join(', ')}`)
  }
  const root = opts.repoRoot ?? findRepoRoot()
  const out: MoveDescription = {
    game_id: gameId,
    payloads: moves.payloads,
    notes: [...moves.notes, ...(moves.simultaneous ? [SIMULTANEOUS] : []), TIMER_ONLY],
  }
  if (moves.doc) {
    out.rules_source = `${moves.doc}, section 5 (Legal actions)`
    try {
      out.rules = markdownSection(readFileSync(join(root, moves.doc), 'utf8'), /^## 5\. /)
    } catch {
      out.rules = `Could not read ${moves.doc} under ${root}.`
    }
  }
  if (moves.stateSchema) {
    out.state_schema_path = moves.stateSchema
    if (opts.includeStateSchema) {
      out.state_schema = JSON.parse(readFileSync(join(root, moves.stateSchema), 'utf8'))
    }
  }
  return out
}
