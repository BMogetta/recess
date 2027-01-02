import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { GameOverPanel } from '@/features/game/components/GameOverPanel'
import { GameTopBar } from '@/features/game/components/GameTopBar'
import gameStyles from '@/features/game/Game.module.css'
import { ReplayView } from '@/features/game/Replay'
import { teamSummary } from '@/features/game/team-result'
import { GameTopBarSlotContext } from '@/features/game/top-bar-slot'
import headerStyles from '@/features/lobby/components/AppHeader.module.css'
import type {
  BorderwatchState,
  BureaucracyState,
  CentralYardState,
  ContainmentProtocolState,
  ForgedProvenanceState,
  RootAccessState,
  TicTacToeState,
} from '@/games/registry'
import { GAME_CARD_GALLERIES, GAME_RENDERERS } from '@/games/registry'
import type { QuickReactionKind } from '@/lib/schema-generated.zod'
import { useAppStore } from '@/stores/store'
import { NotepadButton, NotepadDock } from '@/ui/notepad'
import {
  QUICK_REACTIONS,
  ReactionPicker,
  SeatReactionsProvider,
  type ShownReaction,
} from '@/ui/reactions'
import { testId } from '@/utils/testId'
import { PreviewControlRow, PreviewControls } from '../PreviewControls'
import { applyBorderwatchMove, borderwatchOpponentMove } from './borderwatchFixtures'
import { applyBureaucracyMove } from './bureaucracyFixtures'
import { applyCentralYardMove, centralYardOpponentMove } from './centralYardFixtures'
import { DicePreview } from './DicePreview'
import {
  applyRootAccessDraw,
  applyRootAccessPlay,
  applyTicTacToeMove,
  GAME_SCENARIOS,
  getFixture,
  LOCAL_ID,
  PREVIEW_GAMES,
  type PreviewFixture,
  type PreviewGame,
  type PreviewScenario,
  rootAccessEndRound,
  SCENARIO_LABELS,
} from './fixtures'
import { applyForgedProvenanceMove } from './forgedProvenanceFixtures'
import styles from './GamesPreview.module.css'
import { KitPlayground } from './KitPlayground'
import {
  type GamesPreviewSelection,
  PREVIEW_LANGS,
  PREVIEW_THEMES,
  PREVIEW_VIEWS,
  type PreviewLang,
  type PreviewTheme,
  type PreviewView,
} from './options'
import { applyProtocolMove } from './protocolFixtures'
import { REPLAY_PLAYERS, rootAccessReplayMoves, ticTacToeReplayMoves } from './replayFixtures'
import { SheetPreview } from './SheetPreview'
import { SoloPreview } from './SoloPreview'

export {
  type GamesPreviewSelection,
  PREVIEW_LANGS,
  PREVIEW_THEMES,
  PREVIEW_VIEWS,
  type PreviewLang,
  type PreviewTheme,
  type PreviewView,
} from './options'

export const THEME_LABELS: Record<PreviewTheme, string> = {
  dark: 'Obsidian',
  light: 'Parchment',
  slate: 'Slate',
  ivory: 'Ivory',
}

const VIEW_LABELS: Record<PreviewView, string> = {
  kit: 'Card kit',
  dice: 'Dice',
  sheet: 'Sheet kit',
  gallery: 'Card gallery',
  replay: 'Replay',
  solo: 'Solo run',
  rootaccess: 'Root Access',
  tictactoe: 'TicTacToe',
  centralyard: 'Central Yard',
  borderwatch: 'Borderwatch',
  containmentprotocol: 'Containment Protocol',
  bureaucracy: 'Bureaucracy',
  forgedprovenance: 'Forged Provenance',
}

interface Props extends GamesPreviewSelection {
  onChange: (next: Partial<GamesPreviewSelection>) => void
}

/** Applies a data-theme for the preview and restores the previous one on unmount. */
export function usePreviewTheme(theme: PreviewTheme) {
  const previous = useRef<string | null>(null)
  useEffect(() => {
    previous.current = document.documentElement.getAttribute('data-theme')
    return () => {
      if (previous.current) document.documentElement.setAttribute('data-theme', previous.current)
      else document.documentElement.removeAttribute('data-theme')
    }
  }, [])
  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme)
  }, [theme])
}

/**
 * Dev-only preview of every game renderer with static fixture states and a
 * tiny local reducer, so card motion and layout can be checked in every theme
 * without a backend. A game renders below a stand-in of the app header,
 * exactly as on the real game page; every control floats in
 * `PreviewControls`, out of the layout.
 */
export function GamesPreview({ game, scenario, theme, lang, onChange }: Props) {
  usePreviewTheme(theme)
  usePreviewLang(lang)
  const [resetKey, setResetKey] = useState(0)
  const [rejectNext, setRejectNext] = useState(false)
  const [reactSignal, setReactSignal] = useState(0)
  // A new scenario or a reset starts from a clean fixture: nothing armed.
  const stageKey = `${game}-${scenario}-${resetKey}`
  const [armedFor, setArmedFor] = useState(stageKey)
  if (armedFor !== stageKey) {
    setArmedFor(stageKey)
    setRejectNext(false)
  }

  return (
    <div className={styles.root} {...testId('games-preview')}>
      <PreviewControls>
        <PreviewControlRow label='Game'>
          <Segmented
            label='Game'
            options={PREVIEW_VIEWS}
            value={game}
            getLabel={g => VIEW_LABELS[g]}
            onSelect={g => onChange({ game: g })}
            idPrefix='preview-game'
          />
        </PreviewControlRow>
        {isGameView(game) && (
          <PreviewControlRow label='Scenario'>
            <Segmented
              label='Scenario'
              options={GAME_SCENARIOS[game]}
              value={scenario}
              getLabel={s => SCENARIO_LABELS[s]}
              onSelect={s => onChange({ scenario: s })}
              idPrefix='preview-scenario'
            />
          </PreviewControlRow>
        )}
        <PreviewControlRow label='Theme'>
          <Segmented
            label='Theme'
            options={PREVIEW_THEMES}
            value={theme}
            getLabel={t => THEME_LABELS[t]}
            onSelect={t => onChange({ theme: t })}
            idPrefix='preview-theme'
          />
        </PreviewControlRow>
        <PreviewControlRow label='Language'>
          <Segmented
            label='Language'
            options={PREVIEW_LANGS}
            value={lang ?? 'en'}
            getLabel={l => l.toUpperCase()}
            onSelect={l => onChange({ lang: l })}
            idPrefix='preview-lang'
          />
        </PreviewControlRow>
        <PreviewControlRow label='Tools'>
          <div className={styles.tools}>
            <button
              type='button'
              className='btn btn-ghost btn-sm'
              onClick={() => setResetKey(k => k + 1)}
              {...testId('preview-reset')}
            >
              Reset
            </button>
            {isGameView(game) && (
              <>
                <button
                  type='button'
                  className='btn btn-ghost btn-sm'
                  aria-pressed={rejectNext}
                  onClick={() => setRejectNext(r => !r)}
                  {...testId('preview-reject-next')}
                >
                  {rejectNext ? 'Next move will be rejected' : 'Reject next move'}
                </button>
                <button
                  type='button'
                  className='btn btn-ghost btn-sm'
                  onClick={() => setReactSignal(n => n + 1)}
                  {...testId('preview-reactions')}
                >
                  Opponents react
                </button>
              </>
            )}
          </div>
        </PreviewControlRow>
      </PreviewControls>

      {game === 'kit' && <KitPlayground key={resetKey} />}
      {game === 'dice' && <DicePreview key={resetKey} />}
      {game === 'sheet' && <SheetPreview key={resetKey} />}
      {game === 'gallery' && <CardGalleries />}
      {game === 'replay' && <ReplayPreview key={resetKey} />}
      {game === 'solo' && <SoloPreview key={resetKey} />}
      {isGameView(game) && (
        <>
          <AppHeaderStandIn />
          {/* Below the stand-in header, as the root dock is below the real
              one on the game page. */}
          <NotepadDock>
            <GameStage
              key={stageKey}
              game={game}
              scenario={scenario}
              rejectNext={rejectNext}
              onRejected={() => setRejectNext(false)}
              reactSignal={reactSignal}
            />
          </NotepadDock>
        </>
      )}
    </div>
  )
}

/** Switches the UI language for the preview and restores it on unmount. */
function usePreviewLang(lang: PreviewLang | undefined) {
  const { i18n } = useTranslation()
  const previous = useRef(i18n.language)
  useEffect(() => {
    const initial = previous.current
    return () => {
      void i18n.changeLanguage(initial)
    }
  }, [i18n])
  useEffect(() => {
    if (lang) void i18n.changeLanguage(lang)
  }, [lang, i18n])
}

/**
 * Same box as the real AppHeader (same classes, same icon button sizes), so
 * the game below it gets the height it has in a real session. The notepad
 * toggle is the real one; the other buttons need a signed-in player.
 */
function AppHeaderStandIn() {
  // A signed-in developer already has the real header (and its notepad
  // toggle) above the preview: a second one would take height twice.
  const signedIn = useAppStore(s => s.player !== null)
  if (signedIn) return null
  return (
    <header className={headerStyles.header} {...testId('preview-app-header')}>
      <span className={headerStyles.logo}>
        <span className={headerStyles.logoIcon} aria-hidden='true'>
          ♟
        </span>
        <span className={headerStyles.logoText}>RECESS</span>
      </span>
      <div className={headerStyles.actions}>
        <span className={headerStyles.iconBtn} aria-hidden='true' />
        <span className={headerStyles.iconBtn} aria-hidden='true' />
        <span className={headerStyles.iconBtn} aria-hidden='true' />
        <NotepadButton className={headerStyles.iconBtn} />
        <span className={headerStyles.iconBtn} aria-hidden='true' />
        <span className={headerStyles.divider} aria-hidden='true' />
        <span className={headerStyles.iconBtn} aria-hidden='true' />
      </div>
    </header>
  )
}

/** Game renderer views, which have scenarios (as opposed to kit, gallery, replay). */
function isGameView(view: PreviewView): view is PreviewGame {
  return (PREVIEW_GAMES as readonly string[]).includes(view)
}

/** Games with fixture move histories for the replay view. */
const REPLAY_GAMES = ['rootaccess', 'tictactoe'] as const
type ReplayGame = (typeof REPLAY_GAMES)[number]

/** The real replay view, fed with fixture move histories. */
function ReplayPreview() {
  const [game, setGame] = useState<ReplayGame>('rootaccess')
  const moves = useMemo(
    () => (game === 'rootaccess' ? rootAccessReplayMoves() : ticTacToeReplayMoves()),
    [game],
  )
  return (
    <div className={styles.replayStage} {...testId('preview-replay')}>
      <Segmented
        label='Replay game'
        options={REPLAY_GAMES}
        value={game}
        getLabel={g => VIEW_LABELS[g]}
        onSelect={setGame}
        idPrefix='preview-replay-game'
      />
      <ReplayView key={game} moves={moves} gameId={game} players={REPLAY_PLAYERS} />
    </div>
  )
}

function CardGalleries() {
  return (
    <>
      {Object.entries(GAME_CARD_GALLERIES).map(([id, Gallery]) =>
        Gallery ? <Gallery key={id} /> : null,
      )}
    </>
  )
}

interface SegmentedProps<T extends string> {
  label: string
  options: readonly T[]
  value: T
  getLabel: (v: T) => string
  onSelect: (v: T) => void
  idPrefix: string
}

export function Segmented<T extends string>({
  label,
  options,
  value,
  getLabel,
  onSelect,
  idPrefix,
}: SegmentedProps<T>) {
  return (
    // biome-ignore lint/a11y/useSemanticElements: fieldset adds unwanted chrome to a segmented control
    <div className={styles.segmented} role='group' aria-label={label}>
      {options.map(opt => (
        <button
          type='button'
          key={opt}
          className={styles.segment}
          aria-pressed={opt === value}
          onClick={() => onSelect(opt)}
          {...testId(`${idPrefix}-${opt}`)}
        >
          {getLabel(opt)}
        </button>
      ))}
    </div>
  )
}

// ---------------------------------------------------------------------------
// Stage: renders one renderer inside the real in-game chrome.
// ---------------------------------------------------------------------------

const OPPONENT_THINK_MS = 900
const OPPONENT_POOL = ['ping', 'sniffer', 'firewall', 'backdoor', 'buffer_overflow']

function GameStage({
  game,
  scenario,
  rejectNext,
  onRejected,
  reactSignal,
}: {
  game: PreviewGame
  scenario: PreviewScenario
  /** The next local move is refused, as the server would. */
  rejectNext: boolean
  onRejected: () => void
  /** Bumped by the Opponents react tool: each opponent shows a reaction. */
  reactSignal: number
}) {
  const { t } = useTranslation()
  const [fixture, setFixture] = useState<PreviewFixture<unknown>>(() => getFixture(game, scenario))
  const [topBarSlot, setTopBarSlot] = useState<HTMLElement | null>(null)
  const [moveCount, setMoveCount] = useState(7)
  const [lastMoveAt] = useState(() => new Date().toISOString())
  // Static until the first local move, so screenshots of a fixture are stable.
  const [live, setLive] = useState(false)
  const timers = useRef<number[]>([])
  // Quick reactions stay until the next one, so screenshots are stable.
  const [reactions, setReactions] = useState<ReadonlyMap<string, ShownReaction>>(() => new Map())
  const reactionSeq = useRef(0)

  function react(playerId: string, kind: QuickReactionKind) {
    reactionSeq.current += 1
    const id = `preview-${reactionSeq.current}`
    setReactions(prev => new Map(prev).set(playerId, { id, kind }))
  }

  // The Opponents react tool: every opponent reacts at once.
  const reactedTo = useRef(reactSignal)
  const players = fixture.players
  const localPlayerId = fixture.localPlayerId
  useEffect(() => {
    // Only a press of the tool reacts, not the signal a remounted stage
    // (reset, new scenario) finds already above zero.
    if (reactSignal === reactedTo.current) return
    reactedTo.current = reactSignal
    setReactions(prev => {
      const next = new Map(prev)
      players
        .filter(p => p.id !== localPlayerId)
        .forEach((p, i) => {
          reactionSeq.current += 1
          const kind = QUICK_REACTIONS[(i + 1) % QUICK_REACTIONS.length].kind
          next.set(p.id, { id: `preview-${reactionSeq.current}`, kind })
        })
      return next
    })
  }, [reactSignal, players, localPlayerId])

  useEffect(() => {
    const pending = timers.current
    return () => {
      for (const t of pending) window.clearTimeout(t)
    }
  }, [])

  // Root Access round end: end the fixture's round right after mounting, so
  // the renderer sees the round number go up and opens its round summary.
  // Once only: StrictMode runs mount effects twice in development.
  const roundEnded = useRef(false)
  useEffect(() => {
    if (game !== 'rootaccess' || scenario !== 'roundEnd' || roundEnded.current) return
    roundEnded.current = true
    setFixture(f => ({ ...f, state: rootAccessEndRound(f.state as RootAccessState, LOCAL_ID) }))
  }, [game, scenario])

  // Bot opponents in the preview: whenever it is not the local player's
  // turn in a live Root Access game, play one card after a short pause.
  useEffect(() => {
    if (!live || game !== 'rootaccess' || fixture.isOver || fixture.isSpectator) return
    if (fixture.currentPlayerId === fixture.localPlayerId || !fixture.disabled) return
    const t = window.setTimeout(() => {
      setFixture(f => {
        const s = f.state as RootAccessState
        const card = OPPONENT_POOL[(s.discard_order?.length ?? 0) % OPPONENT_POOL.length]
        const played = applyRootAccessPlay(s, f.currentPlayerId, card)
        const idx = played.players.indexOf(f.currentPlayerId)
        const next = played.players[(idx + 1) % played.players.length]
        return {
          ...f,
          state: applyRootAccessDraw(played, next),
          currentPlayerId: next,
          disabled: next !== f.localPlayerId,
        }
      })
    }, OPPONENT_THINK_MS * 1.4)
    return () => window.clearTimeout(t)
  }, [live, game, fixture])

  // Central Yard preview opponent: one simple move after a short pause.
  useEffect(() => {
    if (!live || game !== 'centralyard' || fixture.isOver || fixture.isSpectator) return
    if (fixture.currentPlayerId === fixture.localPlayerId) return
    const t = window.setTimeout(() => {
      setFixture(f => {
        const s = f.state as CentralYardState
        const next = applyCentralYardMove(s, f.currentPlayerId, centralYardOpponentMove(s))
        return { ...f, state: next, currentPlayerId: f.localPlayerId, disabled: false }
      })
    }, OPPONENT_THINK_MS * 1.4)
    return () => window.clearTimeout(t)
  }, [live, game, fixture])

  // Borderwatch preview opponent: claims, then plays one troop, after a pause.
  useEffect(() => {
    if (!live || game !== 'borderwatch' || fixture.isOver || fixture.isSpectator) return
    if (fixture.currentPlayerId === fixture.localPlayerId) return
    const t = window.setTimeout(() => {
      setFixture(f => {
        const s = f.state as BorderwatchState
        const bot = f.currentPlayerId
        const res = applyBorderwatchMove(s, bot, borderwatchOpponentMove(s, bot))
        const over = res.state.phase === 'game_over'
        return {
          ...f,
          state: res.state,
          currentPlayerId: res.currentPlayerId,
          disabled: res.currentPlayerId !== f.localPlayerId || over,
          isOver: over,
          winnerId: over ? res.state.winner_id || null : null,
        }
      })
    }, OPPONENT_THINK_MS)
    return () => window.clearTimeout(t)
  }, [live, game, fixture])

  function handleMove(payload: Record<string, unknown>): Promise<boolean> {
    if (rejectNext) {
      // Simulates the server refusing the move: nothing changes.
      onRejected()
      return Promise.resolve(false)
    }
    applyMove(payload)
    return Promise.resolve(true)
  }

  function applyMove(payload: Record<string, unknown>) {
    setMoveCount(n => n + 1)
    setLive(true)
    if (game === 'tictactoe') {
      const cell = Number(payload.cell)
      setFixture(f => {
        const s = applyTicTacToeMove(f.state as TicTacToeState, f.localPlayerId, cell)
        const opp = f.players.find(p => p.id !== f.localPlayerId)?.id ?? f.currentPlayerId
        return { ...f, state: s, currentPlayerId: opp, disabled: true }
      })
      timers.current.push(
        window.setTimeout(() => {
          setFixture(f => {
            const s = f.state as TicTacToeState
            const free = s.board.indexOf('')
            const next = free >= 0 ? applyTicTacToeMove(s, f.currentPlayerId, free) : s
            return { ...f, state: next, currentPlayerId: f.localPlayerId, disabled: false }
          })
        }, OPPONENT_THINK_MS),
      )
      return
    }

    if (game === 'containmentprotocol') {
      setFixture(f => ({
        ...f,
        state: applyProtocolMove(f.state as ContainmentProtocolState, f.localPlayerId, payload),
      }))
      return
    }

    if (game === 'bureaucracy') {
      setFixture(f => {
        const res = applyBureaucracyMove(f.state as BureaucracyState, f.localPlayerId, payload)
        return {
          ...f,
          state: res.state,
          currentPlayerId: res.currentPlayerId,
          disabled: res.currentPlayerId !== f.localPlayerId,
        }
      })
      return
    }

    if (game === 'forgedprovenance') {
      setFixture(
        f =>
          applyForgedProvenanceMove(
            f as PreviewFixture<ForgedProvenanceState>,
            payload,
          ) as PreviewFixture<unknown>,
      )
      return
    }

    if (game === 'borderwatch') {
      setFixture(f => {
        const res = applyBorderwatchMove(f.state as BorderwatchState, f.localPlayerId, payload)
        const over = res.state.phase === 'game_over'
        return {
          ...f,
          state: res.state,
          currentPlayerId: res.currentPlayerId,
          disabled: res.currentPlayerId !== f.localPlayerId || over,
          isOver: over,
          winnerId: over ? res.state.winner_id || null : null,
        }
      })
      return
    }

    if (game === 'centralyard') {
      setFixture(f => {
        const s = applyCentralYardMove(f.state as CentralYardState, f.localPlayerId, payload)
        const opp = f.players.find(p => p.id !== f.localPlayerId)?.id ?? f.currentPlayerId
        return { ...f, state: s, currentPlayerId: opp, disabled: true }
      })
      return
    }

    const card = String(payload.card ?? '')
    if (!card || card === 'debugger_resolve') return
    setFixture(f => {
      const s = applyRootAccessPlay(f.state as RootAccessState, f.localPlayerId, card)
      const idx = s.players.indexOf(f.localPlayerId)
      const next = s.players[(idx + 1) % s.players.length]
      return { ...f, state: applyRootAccessDraw(s, next), currentPlayerId: next, disabled: true }
    })
  }

  const Renderer = GAME_RENDERERS[game]
  const isLocalTurn = fixture.currentPlayerId === LOCAL_ID && !fixture.isOver

  let statusText = isLocalTurn ? 'Your turn' : "Opponent's turn"
  if (fixture.isSpectator) statusText = 'Watching...'
  if (fixture.isOver) statusText = fixture.winnerId === LOCAL_ID ? 'You won!' : 'You lost.'
  if (fixture.isOver && fixture.team) statusText = teamSummary(t, game, fixture.team)

  return (
    <div
      className={`${gameStyles.root} ${styles.stage}`}
      data-game-page=''
      {...testId('preview-stage')}
    >
      <div className={gameStyles.panel}>
        <GameTopBar
          gameId={game}
          moveCount={moveCount}
          turnTimeoutSecs={fixture.isOver ? 0 : 60}
          lastMoveAt={lastMoveAt}
          statusText={statusText}
          isOver={fixture.isOver}
          isSuspended={false}
          canPause={!fixture.isOver && !fixture.isSpectator}
          isPausePending={false}
          slotRef={setTopBarSlot}
          reactions={
            fixture.isSpectator ? undefined : (
              <ReactionPicker
                onPick={kind => react(fixture.localPlayerId, kind)}
                current={reactions.get(fixture.localPlayerId)}
                triggerClassName='btn btn-ghost btn-sm'
              />
            )
          }
          onLobby={() => {}}
          onPause={() => {}}
        />
        <div className={gameStyles.boardWrapper}>
          {Renderer && (
            <GameTopBarSlotContext.Provider value={topBarSlot}>
              <SeatReactionsProvider value={reactions}>
                <Renderer
                  gameId={game}
                  gameData={{ current_player_id: fixture.currentPlayerId, data: fixture.state }}
                  localPlayerId={fixture.localPlayerId}
                  onMove={handleMove}
                  disabled={fixture.disabled}
                  isOver={fixture.isOver}
                  players={fixture.players}
                  phase={fixture.phase}
                />
              </SeatReactionsProvider>
            </GameTopBarSlotContext.Provider>
          )}
        </div>
        {fixture.isOver && (
          <GameOverPanel
            gameId={game}
            state={fixture.state}
            players={fixture.players}
            localPlayerId={fixture.localPlayerId}
            isSpectator={fixture.isSpectator}
            result={{
              winnerId: fixture.winnerId,
              isDraw: !fixture.team && !fixture.winnerId,
              team: fixture.team ?? null,
            }}
            rating={null}
            actions={{
              isSpectator: fixture.isSpectator,
              isRanked: false,
              votedRematch: false,
              rematchVotes: 0,
              totalPlayers: fixture.players.length,
              isRematchPending: false,
              onBackToLobby: () => {},
              onViewReplay: () => {},
              onRematch: () => {},
            }}
          />
        )}
      </div>
    </div>
  )
}
