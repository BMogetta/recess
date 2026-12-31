import { useMutation } from '@tanstack/react-query'
import { useBlocker, useNavigate } from '@tanstack/react-router'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { queue } from '@/features/lobby/api'
import { GAME_RENDERERS, GAME_SOUNDS } from '@/games/registry'
import { sessions } from '@/lib/api/sessions'
import { cuesOf, type GameSounds, playSound, sfx } from '@/lib/sfx'
import { acquireWakeLock, releaseWakeLock, requestPermission } from '@/lib/turn-notifier'
import { useQueueStore } from '@/stores/queueStore'
import { useRoomStore } from '@/stores/roomStore'
import { useSettingsStore } from '@/stores/settingsStore'
import { useSocketStore } from '@/stores/socketStore'
import { useAppStore } from '@/stores/store'
import { ErrorMessage } from '@/ui/ErrorMessage'
import { HintsAllowed } from '@/ui/hints'
import { ReactionPicker, SeatReactionsProvider } from '@/ui/reactions'
import { useToast } from '@/ui/Toast'
import { type AppError, catchToAppError } from '@/utils/errors'
import { testAttr, testId } from '@/utils/testId'
import { GameOverPanel } from './components/GameOverPanel'
import { GameTopBar } from './components/GameTopBar'
import { PauseVoteOverlay } from './components/PauseVoteOverlay'
import { SurrenderModal } from './components/SurrenderModal'
import { SuspendedScreen } from './components/SuspendedScreen'
import styles from './Game.module.css'
import { useGameSession } from './hooks/useGameSession'
import { useGameSocket } from './hooks/useGameSocket'
import { usePauseResume } from './hooks/usePauseResume'
import { useQuickReactions } from './hooks/useQuickReactions'
import { useRatingChange } from './hooks/useRatingChange'
import { useRematch } from './hooks/useRematch'
import { type TeamResult, teamSummary } from './team-result'
import { GameTopBarSlotContext } from './top-bar-slot'

export function Game({ sessionId }: { sessionId: string }) {
  const { t } = useTranslation()
  const player = useAppStore(s => s.player)!
  const gateway = useSocketStore(s => s.gateway)
  const leaveRoom = useRoomStore(s => s.leaveRoom)
  const setJoined = useQueueStore(s => s.setJoined)
  const isSpectator = useRoomStore(s => s.isSpectator)
  const socketStatus = useRoomStore(s => s.roomSocketStatus)

  const navigate = useNavigate()
  const toast = useToast()

  const [gameOver, setGameOver] = useState<{
    isOver: boolean
    winnerId: string | null
    isDraw: boolean
    /** Set only for cooperative games. */
    team: TeamResult | null
  }>({ isOver: false, winnerId: null, isDraw: false, team: null })

  const [showSurrenderModal, setShowSurrenderModal] = useState(false)
  const [moveError, setMoveError] = useState<AppError | null>(null)
  const [topBarSlot, setTopBarSlot] = useState<HTMLElement | null>(null)

  // Block navigation (back button, logo click) during active game.
  // Shows surrender modal instead of navigating away.
  const isActiveGame = !gameOver.isOver && !isSpectator
  const blocker = useBlocker({
    shouldBlockFn: () => isActiveGame,
    withResolver: true,
    enableBeforeUnload: () => isActiveGame,
  })

  // Reset all local state when sessionId changes (rematch creates a new session).
  useEffect(() => {
    setGameOver({ isOver: false, winnerId: null, isDraw: false, team: null })
    setShowSurrenderModal(false)
    setMoveError(null)
  }, [])

  // Request notification permission + WakeLock.
  useEffect(() => {
    if (isSpectator) return
    requestPermission()
    acquireWakeLock()
    return () => {
      releaseWakeLock()
    }
  }, [isSpectator])

  // The game's sound map, known once the session loads. A ref, because the
  // game over callback is created before the session is.
  const gameSoundsRef = useRef<GameSounds | undefined>(undefined)

  function handleGameOver(winnerId: string | null, isDraw: boolean, team: TeamResult | null) {
    setGameOver({ isOver: true, winnerId, isDraw, team })
    const sounds = gameSoundsRef.current
    if (team) playSound(sounds, team.outcome === 'defeat' ? 'lose' : 'win')
    else if (isDraw) playSound(sounds, 'tie')
    else if (winnerId === player.id) playSound(sounds, 'win')
    else playSound(sounds, 'lose')
  }

  // --- Hooks -----------------------------------------------------------------

  const { session, gameData, roomPlayers, loadError } = useGameSession({
    sessionId,
    onGameOver: handleGameOver,
  })

  // Preload the game's sounds and play its start.
  const gameId = session?.game_id
  gameSoundsRef.current = gameId ? GAME_SOUNDS[gameId] : undefined
  useEffect(() => {
    if (!gameId) return
    const sounds = GAME_SOUNDS[gameId]
    sfx.preload(...cuesOf(sounds?.map))
    if (!isSpectator) playSound(sounds, 'start')
  }, [gameId, isSpectator])

  const pauseResume = usePauseResume({ sessionId })
  const reactions = useQuickReactions({
    sessionId,
    gateway,
    localPlayerId: player.id,
    players: roomPlayers,
  })
  const rematch = useRematch({ sessionId })
  const ratingChange = useRatingChange({
    playerId: player.id,
    gameId: session?.game_id ?? '',
    startedAt: session?.started_at,
    enabled: gameOver.isOver && !isSpectator && session?.mode === 'ranked',
  })

  // Sync suspended state from initial fetch — covers the "return tomorrow" case.
  useEffect(() => {
    if (session?.suspended_at) pauseResume.setSuspended(true)
  }, [session?.suspended_at, pauseResume.setSuspended])

  // A manager force-closed the session: there is no result to show, so
  // leave the game instead of leaving the player on a dead board.
  const handleRoomClosed = useCallback(
    (endedBy: string | null) => {
      leaveRoom()
      if (endedBy === 'admin') toast.showInfo(t('game.closedByAdmin'))
      navigate({ to: '/', ignoreBlocker: true })
    },
    [leaveRoom, navigate, t, toast.showInfo],
  )

  useGameSocket({
    sessionId,
    gateway,
    pauseResume,
    rematch,
    onGameOver: handleGameOver,
    onRoomClosed: handleRoomClosed,
  })

  // --- Mutations -------------------------------------------------------------

  const move = useMutation({
    mutationFn: (payload: Record<string, unknown>) => sessions.move(sessionId, payload),
    onSuccess: () => {
      // Move accepted — state update arrives via WS (move_applied / game_over).
      setMoveError(null)
    },
    onError: e => setMoveError(catchToAppError(e)),
  })

  const surrender = useMutation({
    mutationFn: () => sessions.surrender(sessionId),
    onSuccess: () => {
      setShowSurrenderModal(false)
      if (blocker.status === 'blocked') blocker.reset()
      leaveRoom()
      // The game_over WS event can arrive after this response, so the
      // active-game blocker would still intercept our own navigation and
      // reopen the surrender modal.
      navigate({ to: '/', ignoreBlocker: true })
    },
    onError: e => {
      toast.showError(catchToAppError(e))
      setShowSurrenderModal(false)
    },
  })

  const backToQueue = useMutation({
    mutationFn: () => queue.join(player.id),
    onMutate: () => useQueueStore.getState().queueEpoch,
    onSuccess: (res, _vars, epoch) => {
      setJoined(epoch, Date.now(), res.estimated_wait_secs)
      leaveRoom()
      navigate({ to: '/' })
    },
    onError: e => {
      toast.showError(catchToAppError(e))
    },
  })

  // --- Handlers --------------------------------------------------------------

  function handleBackToLobby() {
    leaveRoom()
    navigate({ to: '/' })
  }

  function handleViewReplay() {
    leaveRoom()
    navigate({ to: '/sessions/$sessionId/history', params: { sessionId } })
  }

  function handleBackToQueue() {
    backToQueue.mutate()
  }

  // --- Loading state ---------------------------------------------------------

  if (!session || !gameData) {
    return (
      <div className={styles.centered}>
        {loadError ? (
          <ErrorMessage error={catchToAppError(loadError)} />
        ) : (
          <p className='pulse' style={{ color: 'var(--text-muted)', letterSpacing: '0.1em' }}>
            {t('game.loading')}
          </p>
        )}
      </div>
    )
  }

  // --- Derived state ---------------------------------------------------------

  const isMyTurn =
    !isSpectator &&
    gameData.current_player_id === player.id &&
    !gameOver.isOver &&
    !session.finished_at &&
    !pauseResume.isSuspended

  const canPause =
    !isSpectator && !gameOver.isOver && !pauseResume.isSuspended && !pauseResume.votedPause
  const canResume =
    !isSpectator && pauseResume.isSuspended && !pauseResume.votedResume && !gameOver.isOver

  let statusText = ''
  if (gameOver.team) {
    // Cooperative: the whole table won or lost together.
    statusText = teamSummary(t, session.game_id, gameOver.team)
  } else if (isSpectator) {
    if (pauseResume.isSuspended) statusText = t('game.status.paused')
    else if (gameOver.winnerId) statusText = t('game.gameOver')
    else if (gameOver.isDraw) statusText = t('game.draw')
    else statusText = t('game.status.watching')
  } else if (pauseResume.isSuspended) {
    statusText = t('game.status.paused')
  } else if (gameOver.winnerId) {
    statusText =
      gameOver.winnerId === player.id ? t('game.status.youWon') : t('game.status.youLost')
  } else if (gameOver.isDraw) {
    statusText = t('game.draw')
  } else if (isMyTurn) {
    statusText = t('game.yourTurn')
  } else {
    statusText = t('game.opponentTurn')
  }

  const Renderer = GAME_RENDERERS[session.game_id]

  // --- Render ----------------------------------------------------------------

  return (
    <div
      className={`${styles.root} page-enter`}
      data-game-page=''
      {...testAttr('socket-status', socketStatus)}
    >
      <div className={styles.panel}>
        <GameTopBar
          gameId={session.game_id}
          moveCount={session.move_count}
          turnTimeoutSecs={session.turn_timeout_secs}
          lastMoveAt={session.last_move_at ?? session.started_at ?? ''}
          statusText={statusText}
          isOver={gameOver.isOver}
          isSuspended={pauseResume.isSuspended}
          canPause={canPause}
          isPausePending={pauseResume.isPausePending}
          slotRef={setTopBarSlot}
          reactions={
            !isSpectator && !pauseResume.isSuspended ? (
              <ReactionPicker
                onPick={reactions.send}
                disabled={reactions.sendDisabled}
                current={reactions.shown.get(player.id)}
                triggerClassName='btn btn-ghost btn-sm'
              />
            ) : undefined
          }
          onLobby={() =>
            gameOver.isOver || isSpectator ? handleBackToLobby() : setShowSurrenderModal(true)
          }
          onPause={pauseResume.votePause}
          onTimerWarning={() => {
            if (isMyTurn && useSettingsStore.getState().settings.show_timer_warning) {
              playSound(GAME_SOUNDS[session.game_id], 'timer_warning')
            }
          }}
        />

        {!pauseResume.isSuspended && pauseResume.pauseVotes.length > 0 && (
          <PauseVoteOverlay
            votes={pauseResume.pauseVotes}
            required={pauseResume.pauseRequired}
            votedPause={pauseResume.votedPause}
            isPending={pauseResume.isPausePending}
            isSpectator={isSpectator}
            onVote={pauseResume.votePause}
          />
        )}

        {pauseResume.isSuspended && !gameOver.isOver ? (
          <SuspendedScreen
            resumeVotes={pauseResume.resumeVotes}
            resumeRequired={pauseResume.resumeRequired}
            votedResume={pauseResume.votedResume}
            isPending={pauseResume.isResumePending}
            canResume={canResume}
            onResume={pauseResume.voteResume}
            onBackToLobby={handleBackToLobby}
          />
        ) : (
          <div className={styles.boardWrapper}>
            {Renderer ? (
              <GameTopBarSlotContext.Provider value={topBarSlot}>
                <SeatReactionsProvider value={reactions.shown}>
                  {/* Move hints never show in ranked sessions. */}
                  <HintsAllowed allowed={session.mode !== 'ranked'}>
                    <Renderer
                      gameId={session.game_id}
                      gameData={gameData}
                      localPlayerId={player.id}
                      onMove={payload =>
                        // onError above still surfaces the error; this only tells
                        // the renderer whether the move went through.
                        move.mutateAsync(payload).then(
                          () => true,
                          () => false,
                        )
                      }
                      disabled={isSpectator || !isMyTurn || move.isPending}
                      isOver={gameOver.isOver}
                      players={roomPlayers}
                    />
                  </HintsAllowed>
                </SeatReactionsProvider>
              </GameTopBarSlotContext.Provider>
            ) : (
              <p style={{ color: 'var(--text-muted)', fontSize: 13 }}>
                {t('game.noRenderer', { game: session.game_id })}
              </p>
            )}
          </div>
        )}

        {moveError && <ErrorMessage error={moveError} />}

        {/* Quick reactions for screen readers; the bubbles are aria-hidden. */}
        <div className={styles.srOnly} aria-live='polite' {...testId('reaction-announcer')}>
          {reactions.announcement && (
            <span key={reactions.announcement.id}>{reactions.announcement.text}</span>
          )}
        </div>

        {gameOver.isOver && (
          <GameOverPanel
            gameId={session.game_id}
            state={gameData.data}
            players={roomPlayers}
            localPlayerId={player.id}
            isSpectator={isSpectator}
            result={gameOver}
            rating={ratingChange}
            actions={{
              isSpectator,
              isRanked: session.mode === 'ranked',
              votedRematch: rematch.votedRematch,
              rematchVotes: rematch.rematchVotes,
              totalPlayers: rematch.totalPlayers,
              isRematchPending: rematch.isPending,
              isBackToQueuePending: backToQueue.isPending,
              onBackToLobby: handleBackToLobby,
              onViewReplay: handleViewReplay,
              onRematch: rematch.voteRematch,
              onBackToQueue: handleBackToQueue,
            }}
          />
        )}
      </div>

      {(showSurrenderModal || blocker.status === 'blocked') && (
        <SurrenderModal
          onConfirm={() => surrender.mutate()}
          onCancel={() => {
            setShowSurrenderModal(false)
            if (blocker.status === 'blocked') blocker.reset()
          }}
          isPending={surrender.isPending}
        />
      )}
    </div>
  )
}
