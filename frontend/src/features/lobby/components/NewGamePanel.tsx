import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useFlag, useFlagsStatus } from '@unleash/proxy-client-react'
import { useCallback, useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { queue } from '@/features/lobby/api'
import { rooms } from '@/features/room/api'
import { ApiError } from '@/lib/api'
import { Flags } from '@/lib/flags'
import { keys } from '@/lib/queryClient'
import type { GameInfo } from '@/lib/schema-generated.zod'
import { useQueueStore } from '@/stores/queueStore'
import { useAppStore } from '@/stores/store'
import { testId } from '@/utils/testId'
import { RANKED_GAME_ID } from '../gameShowcase'
import { GameShowcase } from './GameShowcase'
import styles from './NewGamePanel.module.css'
import { QueueCooldown } from './QueueCooldown'

type Tab = 'casual' | 'ranked'

function isAlreadyQueued(err: Error | null): boolean {
  return err instanceof ApiError && err.status === 409 && err.message === 'already in queue'
}

interface Props {
  gameList: GameInfo[]
  effectiveGame: string
  onGameChange: (id: string) => void
  disabled?: boolean
}

export function NewGamePanel({ gameList, effectiveGame, onGameChange, disabled }: Props) {
  const player = useAppStore(s => s.player)!
  const queueStatus = useQueueStore(s => s.queueStatus)
  const queueJoinedAt = useQueueStore(s => s.queueJoinedAt)
  const estimatedWaitSecs = useQueueStore(s => s.estimatedWaitSecs)
  const setJoined = useQueueStore(s => s.setJoined)
  const clearQueue = useQueueStore(s => s.clearQueue)

  const { t } = useTranslation()
  const navigate = useNavigate()
  const qc = useQueryClient()

  // Default-on gate: cold-start treats ranked as enabled to avoid flashing a
  // disabled tab during the first Unleash fetch. The app-wide explanation
  // lives in SystemBanner; this hook only drives local UI (tab enabled,
  // Find Match button enabled).
  const { flagsReady } = useFlagsStatus()
  const rankedFlag = useFlag(Flags.RankedMatchmakingEnabled)
  const rankedEnabled = !flagsReady || rankedFlag

  const titleId = useId()
  const [tab, setTab] = useState<Tab>('casual')
  const [joinCode, setJoinCode] = useState('')
  const [elapsed, setElapsed] = useState(0)
  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null)

  // Tick elapsed time while queued
  useEffect(() => {
    if (queueStatus === 'queued' && queueJoinedAt) {
      timerRef.current = setInterval(() => {
        setElapsed(Math.floor((Date.now() - queueJoinedAt) / 1000))
      }, 1000)
    } else {
      if (timerRef.current) clearInterval(timerRef.current)
      setElapsed(0)
    }
    return () => {
      if (timerRef.current) clearInterval(timerRef.current)
    }
  }, [queueStatus, queueJoinedAt])

  // Solo rooms (one seat, never listed) exist only for games that offer them.
  const offersSolo = gameList.some(g => g.id === effectiveGame && g.solo === true)

  const createRoom = useMutation({
    mutationFn: (solo: boolean) => rooms.create(effectiveGame, player.id, undefined, solo),
    onSuccess: view => {
      qc.invalidateQueries({ queryKey: keys.rooms() })
      navigate({
        to: '/rooms/$roomId',
        params: { roomId: view.room.id },
      })
    },
  })

  const joinRoom = useMutation({
    mutationFn: () => rooms.join(joinCode.trim().toUpperCase()),
    onSuccess: view =>
      navigate({
        to: '/rooms/$roomId',
        params: { roomId: view.room.id },
      }),
  })

  // Ranked play exists for one game only. While a search or a match proposal
  // is live the ranked panel is forced open on any game, so the player can
  // always cancel, accept or decline.
  const queueLive = queueStatus !== 'idle'
  const showModes = effectiveGame === RANKED_GAME_ID || queueLive
  const mode: Tab = queueLive ? 'ranked' : showModes ? tab : 'casual'

  // A no-show or decline cooldown keeps the player out of the queue; it is
  // shown with a countdown instead of the Find Match button.
  const cooldownKey = keys.queueCooldown(player.id)
  const cooldown = useQuery({
    queryKey: cooldownKey,
    queryFn: () => queue.cooldown(),
    enabled: mode === 'ranked' && !queueLive,
    staleTime: 0,
    // A cached answer is stale on the next visit: its countdown already ran.
    gcTime: 0,
  })
  const [cooldownOver, setCooldownOver] = useState(false)
  const cooldownSecs = cooldown.data?.retry_after_secs ?? 0
  const cooldownEndsAt = cooldown.dataUpdatedAt + cooldownSecs * 1000
  const cooldownReason = cooldown.data?.reason
  const coolingDown =
    cooldownSecs > 0 && !!cooldownReason && !cooldownOver && cooldownEndsAt > Date.now()
  const refetchCooldown = cooldown.refetch
  useEffect(() => {
    if (cooldown.dataUpdatedAt) setCooldownOver(false)
  }, [cooldown.dataUpdatedAt])
  // Declared before joinQueue uses it below; the mutation reset is read
  // through a ref so this callback stays stable for the countdown.
  const resetJoinRef = useRef<() => void>(() => {})
  const onCooldownExpired = useCallback(() => {
    setCooldownOver(true)
    // The refused join belonged to the cooldown that just ended.
    resetJoinRef.current()
    refetchCooldown()
  }, [refetchCooldown])

  const joinQueue = useMutation({
    mutationFn: () => queue.join(player.id),
    onMutate: () => useQueueStore.getState().queueEpoch,
    onSuccess: (res, _vars, epoch) => setJoined(epoch, Date.now(), res.estimated_wait_secs),
    onError: (err, _vars, epoch) => {
      // The server still has us queued (e.g. after a page reload wiped the
      // store): show the search so the player can see it and cancel.
      if (isAlreadyQueued(err) && epoch !== undefined) setJoined(epoch, Date.now(), null)
      // A cooldown started since the panel last asked: show it.
      if (err instanceof ApiError && err.status === 429) {
        qc.invalidateQueries({ queryKey: cooldownKey })
      }
    },
  })

  const leaveQueue = useMutation({
    mutationFn: () => queue.leave(player.id),
    onSuccess: () => clearQueue(),
  })

  const matchId = useQueueStore(s => s.matchId)

  // A 404 means the proposal is already over (declined, expired or
  // cancelled) and the event that said so was missed: drop the prompt.
  const dropGoneMatch = (err: Error) => {
    if (err instanceof ApiError && err.status === 404) clearQueue()
  }

  const acceptMatch = useMutation({
    mutationFn: () => queue.accept(player.id, matchId!),
    onError: dropGoneMatch,
  })

  // A failed accept (e.g. the match could not be started) is resolved by
  // the server re-queueing us; drop its error once we are back in the queue.
  const resetAccept = acceptMatch.reset
  useEffect(() => {
    if (queueStatus === 'queued') resetAccept()
  }, [queueStatus, resetAccept])

  const declineMatch = useMutation({
    mutationFn: () => queue.decline(player.id, matchId!),
    onSuccess: () => clearQueue(),
    onError: dropGoneMatch,
  })

  resetJoinRef.current = joinQueue.reset

  // The countdown explains a 429 itself; the text is the fallback when the
  // cooldown could not be loaded.
  const queueBanned =
    joinQueue.error instanceof ApiError &&
    joinQueue.error.status === 429 &&
    joinQueue.error.message === 'queue ban active' &&
    !coolingDown

  const error =
    createRoom.error?.message ||
    joinRoom.error?.message ||
    (queueBanned
      ? t('lobby.queueBanned')
      : isAlreadyQueued(joinQueue.error)
        ? ''
        : joinQueue.error?.message) ||
    leaveQueue.error?.message ||
    acceptMatch.error?.message ||
    declineMatch.error?.message ||
    ''

  const formatElapsed = (secs: number) => {
    const m = Math.floor(secs / 60)
      .toString()
      .padStart(2, '0')
    const s = (secs % 60).toString().padStart(2, '0')
    return `${m}:${s}`
  }

  return (
    <section className={styles.section} aria-labelledby={titleId}>
      <h2 id={titleId} className={styles.title}>
        {t('lobby.newGame')}
      </h2>

      <GameShowcase games={gameList} selectedId={effectiveGame} onSelect={onGameChange}>
        {showModes && (
          <div className={styles.tabs}>
            <button
              type='button'
              {...testId('tab-casual')}
              className={`${styles.tab} ${mode === 'casual' ? styles.tabActive : ''}`}
              aria-pressed={mode === 'casual'}
              onClick={() => setTab('casual')}
              disabled={queueLive}
            >
              {t('lobby.casual')}
            </button>
            <button
              type='button'
              {...testId('tab-ranked')}
              className={`${styles.tab} ${mode === 'ranked' ? styles.tabActive : ''}`}
              aria-pressed={mode === 'ranked'}
              onClick={() => setTab('ranked')}
              disabled={!rankedEnabled && !queueLive}
              title={rankedEnabled ? undefined : t('systemStatus.rankedPausedTitle')}
            >
              {t('lobby.ranked')}
            </button>
          </div>
        )}

        <div className={styles.body}>
          {mode === 'casual' && (
            <div className={styles.casualBody}>
              <div className={styles.createRow}>
                <button
                  type='button'
                  {...testId('create-room-btn')}
                  className='btn btn-primary'
                  onClick={() => createRoom.mutate(false)}
                  disabled={disabled || createRoom.isPending || !effectiveGame}
                >
                  {createRoom.isPending && !createRoom.variables
                    ? t('lobby.creatingRoom')
                    : `+ ${t('lobby.createRoom')}`}
                </button>
                {offersSolo && (
                  <button
                    type='button'
                    {...testId('play-solo-btn')}
                    className='btn btn-ghost'
                    onClick={() => createRoom.mutate(true)}
                    disabled={disabled || createRoom.isPending}
                  >
                    {createRoom.isPending && createRoom.variables
                      ? t('lobby.creatingRoom')
                      : t('lobby.playSolo')}
                  </button>
                )}
              </div>

              <div className={styles.joinRow}>
                <input
                  {...testId('join-code-input')}
                  className='input'
                  aria-label={t('lobby.enterCode')}
                  placeholder={t('lobby.enterCode')}
                  value={joinCode}
                  onChange={e => setJoinCode(e.target.value)}
                  onKeyDown={e => e.key === 'Enter' && joinRoom.mutate()}
                  maxLength={6}
                  style={{ textTransform: 'uppercase', letterSpacing: '0.15em' }}
                />
                <button
                  type='button'
                  {...testId('join-btn')}
                  className='btn btn-ghost'
                  onClick={() => joinRoom.mutate()}
                  disabled={disabled || joinRoom.isPending}
                >
                  {t('lobby.join')}
                </button>
              </div>
            </div>
          )}

          {mode === 'ranked' && (
            <div className={styles.rankedBody}>
              {/* A live region must exist before its content changes, so it
                  stays mounted and the cooldown renders inside it. */}
              <div aria-live='polite' role='status'>
                {queueStatus === 'idle' && coolingDown && cooldownReason && (
                  <QueueCooldown
                    reason={cooldownReason}
                    endsAt={cooldownEndsAt}
                    onExpired={onCooldownExpired}
                  />
                )}
              </div>

              {queueStatus === 'idle' && !coolingDown && (
                <button
                  type='button'
                  {...testId('find-match-btn')}
                  className='btn btn-primary'
                  onClick={() => joinQueue.mutate()}
                  disabled={disabled || joinQueue.isPending || !effectiveGame || !rankedEnabled}
                >
                  {joinQueue.isPending ? t('lobby.joiningMatch') : t('lobby.findMatch')}
                </button>
              )}

              {queueStatus === 'queued' && (
                <div {...testId('queue-searching')} className={styles.queueStatus}>
                  <div className={styles.queueTop}>
                    <span className={styles.queueLabel}>
                      <span className={styles.spinner} />
                      {t('lobby.searchingForOpponent')}
                    </span>
                    <span className={styles.queueTimer} {...testId('queue-elapsed')}>
                      {formatElapsed(elapsed)}
                    </span>
                  </div>
                  {estimatedWaitSecs !== null && (
                    <p className={styles.queueEstimate} {...testId('queue-estimate')}>
                      {t('lobby.estimatedWait', { time: formatElapsed(estimatedWaitSecs) })}
                    </p>
                  )}
                  <button
                    type='button'
                    {...testId('cancel-queue-btn')}
                    className='btn btn-ghost'
                    onClick={() => leaveQueue.mutate()}
                    disabled={leaveQueue.isPending}
                    style={{ width: '100%', marginTop: 8 }}
                  >
                    {t('common.cancel')}
                  </button>
                </div>
              )}

              {queueStatus === 'match_found' && (
                <div {...testId('match-found')} className={styles.matchFound}>
                  <span className={styles.matchFoundLabel}>{t('lobby.matchFound')}</span>
                  <div className={styles.matchActions}>
                    <button
                      type='button'
                      {...testId('accept-match-btn')}
                      className='btn btn-primary'
                      onClick={() => acceptMatch.mutate()}
                      disabled={acceptMatch.isPending || declineMatch.isPending}
                    >
                      {t('lobby.acceptMatch')}
                    </button>
                    <button
                      type='button'
                      {...testId('decline-match-btn')}
                      className='btn btn-ghost'
                      onClick={() => declineMatch.mutate()}
                      disabled={acceptMatch.isPending || declineMatch.isPending}
                    >
                      {t('lobby.declineMatch')}
                    </button>
                  </div>
                </div>
              )}

              <p className={styles.rankedNote}>
                {t('lobby.rankedNote')}{' '}
                <span className={styles.ratingWord}>{t('lobby.displayRating')}</span>.
              </p>
            </div>
          )}
        </div>

        {error && <p className={styles.error}>{error}</p>}
      </GameShowcase>
    </section>
  )
}
