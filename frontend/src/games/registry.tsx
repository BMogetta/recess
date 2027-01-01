import type { SimultaneousPhase } from '@/lib/schema-generated.zod'
import type { GameSounds } from '@/lib/sfx'
import type { AvatarSpec } from '@/ui/avatar'
import type { GameShortcuts } from '@/ui/shortcuts'
import type { GameMatchSummary } from '@/ui/summary'
import {
  Borderwatch,
  BorderwatchCardGallery,
  BorderwatchLobbyPreview,
  BorderwatchRules,
  type BorderwatchState,
  borderwatchShortcuts,
  borderwatchSounds,
  borderwatchSummary,
} from './borderwatch'
import {
  Bureaucracy,
  BureaucracyCardGallery,
  BureaucracyLobbyPreview,
  BureaucracyRules,
  type BureaucracyState,
  bureaucracyShortcuts,
  bureaucracySounds,
  bureaucracySummary,
} from './bureaucracy'
import {
  CentralYard,
  CentralYardCardGallery,
  CentralYardLobbyPreview,
  CentralYardRules,
  type CentralYardState,
  centralYardShortcuts,
  centralYardSounds,
  centralYardSummary,
} from './centralyard'
import {
  ContainmentProtocol,
  ContainmentProtocolCardGallery,
  ContainmentProtocolLobbyPreview,
  ContainmentProtocolRules,
  type ContainmentProtocolState,
  containmentProtocolShortcuts,
  containmentProtocolSounds,
  containmentProtocolSummary,
  teamRatingKey,
} from './containmentprotocol'
import {
  ForgedProvenance,
  ForgedProvenanceLobbyPreview,
  ForgedProvenanceRules,
  type ForgedProvenanceState,
  forgedProvenanceShortcuts,
  forgedProvenanceSounds,
  forgedProvenanceSummary,
} from './forgedprovenance'
import {
  RootAccess,
  RootAccessCardGallery,
  RootAccessLobbyPreview,
  RootAccessRules,
  type RootAccessState,
  rootAccessShortcuts,
  rootAccessSounds,
  rootAccessSummary,
} from './rootaccess'
import {
  cellPayload,
  TicTacToeBoard,
  TicTacToeLobbyPreview,
  TicTacToeRules,
  type TicTacToeState,
  ticTacToeShortcuts,
  ticTacToeSounds,
  ticTacToeSummary,
} from './tictactoe'

// ---------------------------------------------------------------------------
// Game renderer registry — add new games here.
// ---------------------------------------------------------------------------

export interface GameData {
  current_player_id: string
  data: unknown
}

interface RendererProps {
  gameId: string
  gameData: GameData
  localPlayerId: string
  /**
   * Sends a move. The returned promise settles with the outcome of the
   * request (true = accepted, false = rejected) and never rejects, so
   * renderers can undo optimistic UI at once. Renderers may ignore it.
   */
  onMove: (payload: Record<string, unknown>) => Promise<boolean>
  disabled: boolean
  isOver: boolean
  /**
   * The simultaneous phase the session is in (who still owes a move, who
   * committed, the local player's own committed move), null or absent
   * outside one. Only games with simultaneous phases read it.
   */
  phase?: SimultaneousPhase | null
  players: {
    id: string
    username: string
    is_bot?: boolean
    bot_profile?: 'easy' | 'medium' | 'hard' | 'aggressive'
    /** From the room's player list; null when it carried none. */
    avatar?: AvatarSpec | null
  }[]
}

type RendererComponent = React.FC<RendererProps>

/** Game state shapes, re-exported for tooling outside src/games (dev preview fixtures). */
export type {
  BorderwatchState,
  BureaucracyState,
  CentralYardState,
  ContainmentProtocolState,
  ForgedProvenanceState,
  RootAccessState,
  TicTacToeState,
}

const TicTacToeRenderer: RendererComponent = ({
  gameData,
  localPlayerId,
  onMove,
  disabled,
  players,
}) => (
  <TicTacToeBoard
    state={gameData.data as TicTacToeState}
    currentPlayerId={gameData.current_player_id}
    localPlayerId={localPlayerId}
    onMove={cell => onMove(cellPayload(cell))}
    disabled={disabled}
    players={players}
  />
)

const RootAccessRenderer: RendererComponent = ({
  gameData,
  localPlayerId,
  onMove,
  disabled,
  isOver,
  players,
}) => (
  <RootAccess
    state={gameData.data as RootAccessState}
    currentPlayerId={gameData.current_player_id}
    localPlayerId={localPlayerId}
    onMove={onMove}
    disabled={disabled}
    isOver={isOver}
    players={players}
  />
)

const CentralYardRenderer: RendererComponent = ({
  gameData,
  localPlayerId,
  onMove,
  disabled,
  isOver,
  players,
}) => (
  <CentralYard
    state={gameData.data as CentralYardState}
    currentPlayerId={gameData.current_player_id}
    localPlayerId={localPlayerId}
    onMove={onMove}
    disabled={disabled}
    isOver={isOver}
    players={players}
  />
)

const BorderwatchRenderer: RendererComponent = ({
  gameData,
  localPlayerId,
  onMove,
  disabled,
  isOver,
  players,
}) => (
  <Borderwatch
    state={gameData.data as BorderwatchState}
    currentPlayerId={gameData.current_player_id}
    localPlayerId={localPlayerId}
    onMove={onMove}
    disabled={disabled}
    isOver={isOver}
    players={players}
  />
)

const ContainmentProtocolRenderer: RendererComponent = ({
  gameData,
  localPlayerId,
  onMove,
  disabled,
  isOver,
  players,
}) => (
  <ContainmentProtocol
    state={gameData.data as ContainmentProtocolState}
    currentPlayerId={gameData.current_player_id}
    localPlayerId={localPlayerId}
    onMove={onMove}
    disabled={disabled}
    isOver={isOver}
    players={players}
  />
)

const BureaucracyRenderer: RendererComponent = ({
  gameData,
  localPlayerId,
  onMove,
  disabled,
  isOver,
  players,
}) => (
  <Bureaucracy
    state={gameData.data as BureaucracyState}
    currentPlayerId={gameData.current_player_id}
    localPlayerId={localPlayerId}
    onMove={onMove}
    disabled={disabled}
    isOver={isOver}
    players={players}
  />
)

const ForgedProvenanceRenderer: RendererComponent = ({
  gameData,
  localPlayerId,
  onMove,
  disabled,
  isOver,
  players,
  phase,
}) => (
  <ForgedProvenance
    state={gameData.data as ForgedProvenanceState}
    currentPlayerId={gameData.current_player_id}
    localPlayerId={localPlayerId}
    onMove={onMove}
    disabled={disabled}
    isOver={isOver}
    players={players}
    phase={phase}
  />
)

export const GAME_RENDERERS: Partial<Record<string, RendererComponent>> = {
  tictactoe: TicTacToeRenderer,
  rootaccess: RootAccessRenderer,
  centralyard: CentralYardRenderer,
  borderwatch: BorderwatchRenderer,
  containmentprotocol: ContainmentProtocolRenderer,
  bureaucracy: BureaucracyRenderer,
  forgedprovenance: ForgedProvenanceRenderer,
}

// ---------------------------------------------------------------------------
// End of match summaries: each game's reason line and body for the shared
// summary dialog (the platform adds the headline, rating and actions).
// ---------------------------------------------------------------------------

export const GAME_SUMMARIES: Partial<Record<string, GameMatchSummary<unknown>>> = {
  tictactoe: ticTacToeSummary as GameMatchSummary<unknown>,
  rootaccess: rootAccessSummary as GameMatchSummary<unknown>,
  centralyard: centralYardSummary as GameMatchSummary<unknown>,
  borderwatch: borderwatchSummary as GameMatchSummary<unknown>,
  containmentprotocol: containmentProtocolSummary as GameMatchSummary<unknown>,
  bureaucracy: bureaucracySummary as GameMatchSummary<unknown>,
  forgedprovenance: forgedProvenanceSummary as GameMatchSummary<unknown>,
}

// ---------------------------------------------------------------------------
// Cooperative games: rating label (an i18n key) for a final team score. The
// game-over banner shows it next to the team result.
// ---------------------------------------------------------------------------

export const GAME_TEAM_RATINGS: Partial<
  Record<string, (score: number, maxScore: number) => string>
> = {
  containmentprotocol: teamRatingKey,
}

// ---------------------------------------------------------------------------
// Card galleries: every card face of a card game, for the dev preview.
// ---------------------------------------------------------------------------

export const GAME_CARD_GALLERIES: Partial<Record<string, React.FC>> = {
  rootaccess: RootAccessCardGallery,
  borderwatch: BorderwatchCardGallery,
  centralyard: CentralYardCardGallery,
  containmentprotocol: ContainmentProtocolCardGallery,
  bureaucracy: BureaucracyCardGallery,
}

// ---------------------------------------------------------------------------
// Lobby previews: a small decorative vignette of each game's table for the
// lobby's game showcase. 'hero' fills the featured stage, 'thumb' a picker
// tile. Both fill their container and are aria-hidden: the lobby prints the
// game's name and facts next to them.
// ---------------------------------------------------------------------------

export type LobbyPreviewVariant = 'hero' | 'thumb'

export const GAME_LOBBY_PREVIEWS: Partial<
  Record<string, React.FC<{ variant?: LobbyPreviewVariant }>>
> = {
  tictactoe: TicTacToeLobbyPreview,
  rootaccess: RootAccessLobbyPreview,
  centralyard: CentralYardLobbyPreview,
  borderwatch: BorderwatchLobbyPreview,
  containmentprotocol: ContainmentProtocolLobbyPreview,
  bureaucracy: BureaucracyLobbyPreview,
  forgedprovenance: ForgedProvenanceLobbyPreview,
}

// ---------------------------------------------------------------------------
// Keyboard shortcuts: each game's rebindable actions (scoped to the game id),
// its fixed keys, and whether it shows a BoardStage or a hand (whose shared
// keys then apply too). Read by the shortcuts overlay, the keyboard settings
// and the app hotkey catalog (features/shortcuts).
// ---------------------------------------------------------------------------

export const GAME_SHORTCUTS: Partial<Record<string, GameShortcuts>> = {
  tictactoe: ticTacToeShortcuts,
  rootaccess: rootAccessShortcuts,
  centralyard: centralYardShortcuts,
  borderwatch: borderwatchShortcuts,
  containmentprotocol: containmentProtocolShortcuts,
  bureaucracy: bureaucracyShortcuts,
  forgedprovenance: forgedProvenanceShortcuts,
}

// ---------------------------------------------------------------------------
// Sound maps: every event of each game with the sound we chose for it. The
// game page plays the session events (start, turn, timer warning, results)
// from here; each renderer plays its own events from its package.
// ---------------------------------------------------------------------------

export const GAME_SOUNDS: Partial<Record<string, GameSounds>> = {
  tictactoe: ticTacToeSounds,
  rootaccess: rootAccessSounds,
  centralyard: centralYardSounds,
  borderwatch: borderwatchSounds,
  containmentprotocol: containmentProtocolSounds,
  bureaucracy: bureaucracySounds,
  forgedprovenance: forgedProvenanceSounds,
}

// ---------------------------------------------------------------------------
// Game rules registry — used by RulesModal.
// ---------------------------------------------------------------------------

interface RulesEntry {
  id: string
  label: string
  // handCards is a generic pass-through from RulesModal — each game's rules
  // component narrows to its own card-name union internally.
  component: React.FC<{ handCards?: string[] }>
}

export const GAME_RULES: RulesEntry[] = [
  { id: 'tictactoe', label: 'TicTacToe', component: TicTacToeRules },
  { id: 'rootaccess', label: 'Root Access', component: RootAccessRules },
  { id: 'centralyard', label: 'Central Yard', component: CentralYardRules },
  { id: 'borderwatch', label: 'Borderwatch', component: BorderwatchRules },
  {
    id: 'containmentprotocol',
    label: 'Containment Protocol',
    component: ContainmentProtocolRules,
  },
  { id: 'bureaucracy', label: 'Bureaucracy', component: BureaucracyRules },
  { id: 'forgedprovenance', label: 'Forged Provenance', component: ForgedProvenanceRules },
]
