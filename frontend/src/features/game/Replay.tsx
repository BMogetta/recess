import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import { rooms } from '@/features/room/api'
import { GAME_RENDERERS, type GameData } from '@/games/registry'
import { sessions } from '@/lib/api/sessions'
import { keys } from '@/lib/queryClient'
import type { Move, RoomPlayer, SessionEvent } from '@/lib/schema-generated.zod'
import { useAppStore } from '@/stores/store'
import type { AvatarSpec } from '@/ui/avatar'
import { withBotDisplayNames } from '@/utils/botNames'
import { testId } from '@/utils/testId'
import styles from './Replay.module.css'
import { asTeamResult, type TeamResult, teamOutcomeLabel } from './team-result'

// Renderer shape for the `players` prop — a strict subset of RoomPlayer.
type ReplayPlayer = {
  id: string
  username: string
  is_bot?: boolean
  bot_profile?: 'easy' | 'medium' | 'hard' | 'aggressive'
  avatar?: AvatarSpec | null
}

function toReplayPlayer(p: RoomPlayer): ReplayPlayer {
  return {
    id: p.id,
    username: p.username,
    is_bot: p.is_bot,
    bot_profile: p.bot_profile,
    avatar: p.avatar ?? null,
  }
}

// --- Helpers -----------------------------------------------------------------

// Locale keys, literal so a missing key shows up in the locale key check.
const EVENT_LABEL_KEYS: Record<string, string> = {
  game_started: 'game.replay.events.game_started',
  move_applied: 'game.replay.events.move_applied',
  game_over: 'game.replay.events.game_over',
  turn_timeout: 'game.replay.events.turn_timeout',
  player_connected: 'game.replay.events.player_connected',
  player_disconnected: 'game.replay.events.player_disconnected',
  spectator_joined: 'game.replay.events.spectator_joined',
  spectator_left: 'game.replay.events.spectator_left',
  player_surrendered: 'game.replay.events.player_surrendered',
  rematch_voted: 'game.replay.events.rematch_voted',
  session_suspended: 'game.replay.events.session_suspended',
  session_resumed: 'game.replay.events.session_resumed',
}

const ENDED_BY_KEYS: Record<string, string> = {
  win: 'game.replay.endedByReason.win',
  draw: 'game.replay.endedByReason.draw',
  forfeit: 'game.replay.endedByReason.forfeit',
  timeout: 'game.replay.endedByReason.timeout',
  ready_timeout: 'game.replay.endedByReason.ready_timeout',
  suspended: 'game.replay.endedByReason.suspended',
  admin: 'game.replay.endedByReason.admin',
}

const EVENT_ACCENT: Record<string, string> = {
  game_started: 'var(--amber)',
  game_over: 'var(--amber)',
  move_applied: 'var(--text)',
  turn_timeout: 'var(--danger)',
  player_surrendered: 'var(--danger)',
  player_connected: 'var(--success)',
  player_disconnected: 'var(--text-muted)',
  spectator_joined: 'var(--text-muted)',
  spectator_left: 'var(--text-muted)',
  rematch_voted: 'var(--text)',
}

function formatTime(iso: string | undefined): string | null {
  if (!iso) return null
  const d = new Date(iso)
  return d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

function formatRelative(iso: string, baseIso: string): string {
  const ms = new Date(iso).getTime() - new Date(baseIso).getTime()
  if (ms < 0) return '+0.0s'
  const s = (ms / 1000).toFixed(1)
  return `+${s}s`
}

// --- Components --------------------------------------------------------------

function EventRow({ event, base, index }: { event: SessionEvent; base: string; index: number }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const labelKey = EVENT_LABEL_KEYS[event.event_type]
  const label = labelKey ? t(labelKey) : event.event_type
  const accent = EVENT_ACCENT[event.event_type] ?? 'var(--text-muted)'
  const hasPayload =
    event.payload != null &&
    typeof event.payload === 'object' &&
    Object.keys(event.payload).length > 0

  return (
    <div
      className={`${styles.eventRow} ${open ? styles.eventRowOpen : ''}`}
      style={{ animationDelay: `${index * 30}ms` }}
      {...testId('event-row')}
    >
      <div className={styles.eventMeta}>
        <span className={styles.eventIndex}>{String(index + 1).padStart(3, '0')}</span>
        <span className={styles.eventDot} style={{ background: accent }} />
        <span className={styles.eventTime}>{formatRelative(event.occurred_at, base)}</span>
        <span className={styles.eventLabel} style={{ color: accent }}>
          {label}
        </span>
        {hasPayload && (
          <button
            type='button'
            className={styles.eventToggle}
            onClick={() => setOpen(o => !o)}
            aria-label={t('game.replay.togglePayload')}
            {...testId('event-toggle')}
          >
            {open ? '▲' : '▼'}
          </button>
        )}
      </div>
      {open && hasPayload && (
        <pre className={styles.eventPayload} {...testId('event-payload')}>
          {JSON.stringify(event.payload, null, 2)}
        </pre>
      )}
    </div>
  )
}

// --- Replay ------------------------------------------------------------------

export function ReplayView({
  moves,
  gameId,
  players = [],
}: {
  moves: Move[]
  gameId: string
  players?: ReplayPlayer[]
}) {
  const { t } = useTranslation()
  const [step, setStep] = useState(0)

  if (moves.length === 0) {
    return (
      <div className={styles.replayEmpty}>
        <span>{t('game.replay.noMoves')}</span>
      </div>
    )
  }

  const currentMove = moves[step - 1] ?? null
  const stateAfter = currentMove?.state_after
    ? (() => {
        try {
          return JSON.parse(atob(currentMove.state_after!)) as GameData
        } catch {
          return null
        }
      })()
    : null

  const Renderer = GAME_RENDERERS[gameId]

  return (
    <div className={styles.replayRoot}>
      <div className={styles.replayHeader}>
        <span className={styles.replayStep} {...testId('replay-step-label')}>
          {step === 0
            ? t('game.replay.initialState')
            : t('game.replay.moveOf', { step, total: moves.length })}
        </span>
        {currentMove && (
          <span className={styles.replayTime}>
            {new Date(currentMove.applied_at).toLocaleTimeString()}
          </span>
        )}
      </div>

      <div className={styles.replayBoard} {...testId('replay-board')}>
        {step === 0 ? (
          <div className={styles.replayNoRenderer} {...testId('replay-initial-placeholder')}>
            <span>{t('game.replay.startingPosition')}</span>
          </div>
        ) : Renderer && stateAfter ? (
          <Renderer
            gameId={gameId}
            gameData={stateAfter}
            localPlayerId=''
            onMove={() => Promise.resolve(false)}
            disabled={true}
            isOver={step === moves.length}
            players={players}
          />
        ) : (
          <div className={styles.replayNoRenderer}>
            <span>
              <Trans
                i18nKey='game.replay.noRenderer'
                values={{ game: t(`lobby.gameNames.${gameId}`, { defaultValue: gameId }) }}
                components={{ b: <strong /> }}
              />
            </span>
            {stateAfter && (
              <pre className={styles.replayStateJson}>{JSON.stringify(stateAfter, null, 2)}</pre>
            )}
          </div>
        )}
      </div>

      <div className={styles.replayControls}>
        <button
          type='button'
          className={`btn btn-ghost ${styles.replayBtn}`}
          onClick={() => setStep(0)}
          disabled={step === 0}
          aria-label={t('game.replay.first')}
        >
          ⏮
        </button>
        <button
          type='button'
          className={`btn btn-ghost ${styles.replayBtn}`}
          onClick={() => setStep(s => Math.max(0, s - 1))}
          disabled={step === 0}
          aria-label={t('game.replay.previous')}
        >
          ←
        </button>

        <div className={styles.replaySliderWrap}>
          <input
            type='range'
            aria-label={t('game.replay.step')}
            min={0}
            max={moves.length}
            value={step}
            onChange={e => setStep(Number(e.target.value))}
            className={styles.replaySlider}
          />
          <div
            className={styles.replaySliderFill}
            style={{ width: `${(step / moves.length) * 100}%` }}
          />
        </div>

        <button
          type='button'
          className={`btn btn-ghost ${styles.replayBtn}`}
          {...testId('replay-next-btn')}
          onClick={() => setStep(s => Math.min(moves.length, s + 1))}
          disabled={step === moves.length}
          aria-label={t('game.replay.next')}
        >
          →
        </button>
        <button
          type='button'
          className={`btn btn-ghost ${styles.replayBtn}`}
          {...testId('replay-last-btn')}
          onClick={() => setStep(moves.length)}
          disabled={step === moves.length}
          aria-label={t('game.replay.last')}
        >
          ⏭
        </button>
      </div>
    </div>
  )
}

// --- Page --------------------------------------------------------------------

type Tab = 'events' | 'replay'

export function Replay({ sessionId }: { sessionId: string }) {
  const { t } = useTranslation()
  const player = useAppStore(s => s.player)!
  const [tab, setTab] = useState<Tab>('events')

  const { data: sessionData, isLoading: sessionLoading } = useQuery({
    queryKey: keys.session(sessionId!),
    queryFn: () => sessions.get(sessionId!),
    staleTime: 0,
    gcTime: 0,
  })

  const { data: eventsData, isLoading: eventsLoading } = useQuery({
    queryKey: ['session-events', sessionId],
    queryFn: () => sessions.events(sessionId!),
    staleTime: 60_000,
  })

  const { data: movesData, isLoading: movesLoading } = useQuery({
    queryKey: ['session-history', sessionId],
    queryFn: () => sessions.history(sessionId!),
    staleTime: 60_000,
  })

  const session = sessionData?.session

  // Pull the room participants so the replay renderer can resolve usernames
  // instead of falling back to truncated player IDs. Skipped until the
  // session response tells us which room to ask for.
  const { data: roomData } = useQuery({
    queryKey: keys.room(session?.room_id ?? ''),
    queryFn: () => rooms.get(session!.room_id),
    enabled: !!session?.room_id,
    staleTime: 60_000,
  })

  const isLoading = sessionLoading || eventsLoading || movesLoading
  const result = sessionData?.result
  const events = eventsData ?? []
  const moves = movesData ?? []
  const participants = withBotDisplayNames(roomData?.players ?? [], t).map(toReplayPlayer)
  const baseTime = events[0]?.occurred_at ?? session?.started_at ?? new Date().toISOString()

  // A one-loser game names the loser instead of a single winner: everyone
  // else won, as the live game over status reads it.
  const loserId = result?.winner_id ? undefined : result?.loser_id
  const isWinner = result?.winner_id === player.id || (!!loserId && loserId !== player.id)
  const isLoser = (!!result?.winner_id && !isWinner) || loserId === player.id
  const isDraw = result?.is_draw ?? false
  // Cooperative games share one team result instead of a winner.
  const team = asTeamResult(result?.team)
  const teamBadge: Record<TeamResult['outcome'], string> = {
    victory: 'win',
    defeat: 'loss',
    completed: 'draw',
  }

  return (
    <div className={`${styles.root} page-enter`}>
      <div className={styles.container}>
        {/* Header */}
        <header className={styles.header}>
          <div className={styles.headerCenter}>
            <span className={styles.gameLabel}>
              {session?.game_id
                ? t(`lobby.gameNames.${session.game_id}`, { defaultValue: session.game_id })
                : '—'}
            </span>
            <span className={styles.sessionId}>{sessionId?.slice(0, 8).toUpperCase()}</span>
          </div>
          {session?.finished_at && team && (
            <div
              className={styles.resultBadge}
              {...testId('result-badge')}
              data-result={teamBadge[team.outcome]}
            >
              {t('game.team.score', { score: team.score, max: team.max_score })}
              {' · '}
              {teamOutcomeLabel(t, team, session.solo === true)}
            </div>
          )}
          {session?.finished_at && !team && (
            <div
              className={styles.resultBadge}
              {...testId('result-badge')}
              data-result={isWinner ? 'win' : isDraw ? 'draw' : 'loss'}
            >
              {isWinner
                ? t('game.replay.result.win')
                : isDraw
                  ? t('game.replay.result.draw')
                  : isLoser
                    ? t('game.replay.result.loss')
                    : t('game.replay.result.ended')}
            </div>
          )}
        </header>

        {/* Stats bar */}
        {session && (
          <div className={styles.statsBar}>
            <div className={styles.stat}>
              <span className={styles.statLabel}>{t('game.replay.moves')}</span>
              <span className={styles.statValue} {...testId('stat-move-count')}>
                {session.move_count}
              </span>
            </div>
            <div className={styles.statDivider} />
            <div className={styles.stat}>
              <span className={styles.statLabel}>{t('game.replay.started')}</span>
              <span className={styles.statValue}>{formatTime(session.started_at)}</span>
            </div>
            {session.finished_at && (
              <>
                <div className={styles.statDivider} />
                <div className={styles.stat}>
                  <span className={styles.statLabel}>{t('game.replay.duration')}</span>
                  <span className={styles.statValue}>
                    {t('game.replay.durationSeconds', {
                      s: Math.round(
                        (new Date(session.finished_at).getTime() -
                          new Date(session.started_at!).getTime()) /
                          1000,
                      ),
                    })}
                  </span>
                </div>
                <div className={styles.statDivider} />
                <div className={styles.stat}>
                  <span className={styles.statLabel}>{t('game.replay.endedBy')}</span>
                  <span className={styles.statValue}>
                    {result?.ended_by
                      ? ENDED_BY_KEYS[result.ended_by]
                        ? t(ENDED_BY_KEYS[result.ended_by])
                        : result.ended_by
                      : '—'}
                  </span>
                </div>
              </>
            )}
            <div className={styles.statDivider} />
            <div className={styles.stat}>
              <span className={styles.statLabel}>{t('game.replay.eventCount')}</span>
              <span className={styles.statValue}>{events.length}</span>
            </div>
          </div>
        )}

        {/* Tabs */}
        <div className={styles.tabs}>
          <button
            type='button'
            className={`${styles.tab} ${tab === 'events' ? styles.tabActive : ''}`}
            {...testId('tab-events')}
            onClick={() => setTab('events')}
          >
            {t('game.replay.tabEvents')}
          </button>
          <button
            type='button'
            className={`${styles.tab} ${tab === 'replay' ? styles.tabActive : ''}`}
            {...testId('tab-replay')}
            onClick={() => setTab('replay')}
          >
            {t('game.replay.tabReplay')}
          </button>
        </div>

        {/* Content */}
        {isLoading ? (
          <div className={styles.loading}>
            <span className='pulse'>{t('game.replay.loading')}</span>
          </div>
        ) : tab === 'events' ? (
          <div className={styles.eventList}>
            {events.length === 0 ? (
              <div className={styles.empty}>{t('game.replay.noEvents')}</div>
            ) : (
              events.map((ev, i) => <EventRow key={ev.id} event={ev} base={baseTime} index={i} />)
            )}
          </div>
        ) : (
          <ReplayView moves={moves} gameId={session?.game_id ?? ''} players={participants} />
        )}
      </div>
    </div>
  )
}
