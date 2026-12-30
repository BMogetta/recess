import { useNavigate } from '@tanstack/react-router'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { gameRegistry } from '@/features/lobby/api'
import { bots, rooms } from '@/features/room/api'
import type { BotProfile, GameInfo, LobbySetting } from '@/lib/schema-generated.zod'
import { useRoomStore } from '@/stores/roomStore'
import { useSocketStore } from '@/stores/socketStore'
import { useAppStore } from '@/stores/store'
import { useToast } from '@/ui/Toast'
import { botNumbers, withBotDisplayNames } from '@/utils/botNames'
import { type AppError, catchToAppError, error, ok } from '@/utils/errors'
import { formatPlayerCount } from '@/utils/playerCount'
import { testAttr, testId } from '@/utils/testId'
import { BotSection } from './components/BotSection'
import { ChatPopover } from './components/ChatPopover'
import { ConnectionBanner } from './components/ConnectionBanner'
import { InviteCode } from './components/InviteCode'
import { PlayerList } from './components/PlayerList'
import { RoomActions } from './components/RoomActions'
import { RoomSettings } from './components/RoomSettings'
import { BotIcon, ChatIcon, InviteIcon, RoomToolbar, SettingsIcon } from './components/RoomToolbar'
import styles from './Room.module.css'

type PopoverId = 'settings' | 'bot' | 'invite' | 'chat'

export function Room({ roomId }: { roomId: string }) {
  const { t } = useTranslation()
  const player = useAppStore(s => s.player)!
  const joinRoom = useRoomStore(s => s.joinRoom)
  const gateway = useSocketStore(s => s.gateway)
  const leaveRoom = useRoomStore(s => s.leaveRoom)
  const setIsSpectator = useRoomStore(s => s.setIsSpectator)
  const setOwnerId = useRoomStore(s => s.setOwnerId)
  const view = useRoomStore(s => s.view)
  const ownerId = useRoomStore(s => s.ownerId)
  const settings = useRoomStore(s => s.settings)
  const spectatorCount = useRoomStore(s => s.spectatorCount)
  const socketStatus = useRoomStore(s => s.roomSocketStatus)
  const navigate = useNavigate()
  const toast = useToast()

  const [starting, setStarting] = useState(false)
  const [startError, setStartError] = useState<AppError | null>(null)
  const [settingDescriptors, setSettingDescriptors] = useState<LobbySetting[]>([])
  const [gameInfo, setGameInfo] = useState<GameInfo | null>(null)
  const [activePopover, setActivePopover] = useState<PopoverId | null>(null)

  // --- Bot state --------------------------------------------------------------
  const [botProfiles, setBotProfiles] = useState<BotProfile[]>([])
  const [selectedProfile, setSelectedProfile] = useState('medium')
  const [addingBot, setAddingBot] = useState(false)
  const [botError, setBotError] = useState<AppError | null>(null)
  const [gameHasBotAdapter, setGameHasBotAdapter] = useState(false)
  const [removingBotId, setRemovingBotId] = useState<string | null>(null)

  // --- Mute state (local, in-memory only) ------------------------------------
  const [mutedIds, setMutedIds] = useState<Set<string>>(new Set())
  const [muteAll, setMuteAll] = useState(false)

  function handleMute(targetId: string) {
    setMutedIds(prev => new Set([...prev, targetId]))
  }
  function handleUnmute(targetId: string) {
    setMutedIds(prev => {
      const next = new Set(prev)
      next.delete(targetId)
      return next
    })
  }
  function handleMuteAll() {
    setMuteAll(true)
  }
  function handleUnmuteAll() {
    setMuteAll(false)
    setMutedIds(new Set())
  }

  // Track whether we're navigating to the game — socket must survive that transition.
  const navigatingToGameRef = useRef(false)

  // --- Stable refs for socket handler ----------------------------------------
  const navigateRef = useRef(navigate)
  const toastRef = useRef(toast)
  useEffect(() => {
    navigateRef.current = navigate
  }, [navigate])
  useEffect(() => {
    toastRef.current = toast
  }, [toast])

  const refresh = useCallback(() => {
    rooms
      .get(roomId)
      .then(v => {
        useRoomStore.setState({ view: v, settings: v.settings ?? {} })
      })
      .catch(e => {
        const err = catchToAppError(e)
        if (err.reason === 'NOT_FOUND') {
          navigateRef.current({ to: '/' })
        } else {
          toastRef.current.showError(err)
        }
      })
  }, [roomId])

  const refreshRef = useRef(refresh)
  useEffect(() => {
    refreshRef.current = refresh
  }, [refresh])

  // --- Initial fetch (independent of socket) ---------------------------------
  useEffect(() => {
    refresh()
  }, [refresh])

  // --- WebSocket connection --------------------------------------------------
  useEffect(() => {
    navigatingToGameRef.current = false
    joinRoom(roomId)
    return () => {
      // Clean up socket when leaving the room flow entirely (browser back, URL change).
      // Skip cleanup when navigating to /game — the socket must survive that transition.
      if (!navigatingToGameRef.current) {
        leaveRoom()
      }
    }
  }, [roomId, player.id, joinRoom, leaveRoom])

  useEffect(() => {
    if (!view) return
    setOwnerId(view.room.owner_id)
    const spectator = !view.players.some(p => p.id === player.id)
    setIsSpectator(spectator)

    // If the room already has an active game, navigate directly.
    // This handles spectators arriving after game_started was broadcast,
    // and participants reconnecting after a page refresh.
    if (view.active_session_id) {
      navigatingToGameRef.current = true
      navigate({ to: '/game/$sessionId', params: { sessionId: view.active_session_id } })
    }
  }, [view, player.id, setIsSpectator, navigate])

  useEffect(() => {
    if (!view) return
    gameRegistry
      .list()
      .then(games => {
        const game = games.find(g => g.id === view.room.game_id)
        if (game) {
          setSettingDescriptors(game.settings)
          setGameInfo(game)
        }
      })
      .catch(() => {})
  }, [view?.room.game_id, view])

  useEffect(() => {
    bots
      .profiles()
      .then(profiles => {
        setBotProfiles(profiles)
        setGameHasBotAdapter(profiles.length > 0)
        if (profiles.length > 0) setSelectedProfile(profiles[0].name)
      })
      .catch(() => {})
  }, [])

  // --- Socket event handler --------------------------------------------------
  const startingRef = useRef(starting)
  useEffect(() => {
    startingRef.current = starting
  }, [starting])

  useEffect(() => {
    if (!gateway) return
    refreshRef.current()

    const off = gateway.on(event => {
      if (event.type === 'player_joined' || event.type === 'player_left') refreshRef.current()
      if (event.type === 'game_started') {
        if (!startingRef.current) {
          navigatingToGameRef.current = true
          navigateRef.current({
            to: '/game/$sessionId',
            params: { sessionId: event.payload.session.id },
          })
        }
      }
      if (event.type === 'owner_changed') refreshRef.current()
      if (event.type === 'room_closed') navigateRef.current({ to: '/' })
    })

    return () => off()
  }, [gateway])

  // --- Actions ---------------------------------------------------------------

  async function handleStart() {
    setStarting(true)
    setStartError(null)

    const [err, session] = await rooms
      .start(roomId)
      .then(s => ok(s))
      .catch(e => error(catchToAppError(e)))

    if (err) {
      setStartError(err)
      setStarting(false)
      return
    }

    navigatingToGameRef.current = true
    navigate({ to: '/game/$sessionId', params: { sessionId: session.id } })
  }

  async function handleLeave() {
    // Unsubscribe first: the leave makes the gateway drop this socket from
    // the room, and that must not read as losing access.
    leaveRoom()
    await rooms.leave(roomId).catch(() => {})
    navigate({ to: '/' })
  }

  async function handleAddBot() {
    setAddingBot(true)
    setBotError(null)

    const [err] = await bots
      .add(roomId, player.id, selectedProfile)
      .then(p => ok(p))
      .catch(e => error(catchToAppError(e)))

    if (err) {
      setBotError(err)
    } else {
      refreshRef.current()
      setActivePopover(null)
    }
    setAddingBot(false)
  }

  async function handleRemoveBot(botId: string) {
    setRemovingBotId(botId)

    const [err] = await bots
      .remove(roomId, player.id, botId)
      .then(() => ok(null))
      .catch(e => error(catchToAppError(e)))

    if (err) {
      toast.showError(err)
    } else {
      refreshRef.current()
    }
    setRemovingBotId(null)
  }

  function handleSettingChange(key: string, value: string) {
    useRoomStore.getState().updateSetting(key, value)
  }

  function togglePopover(id: PopoverId) {
    setActivePopover(prev => (prev === id ? null : id))
  }

  // --- Render ----------------------------------------------------------------

  if (!view) {
    return (
      <div className={styles.loading}>
        <p className='pulse'>{t('room.loading')}</p>
      </div>
    )
  }

  const { room } = view
  // Bots keep their technical username as identity; the list and chat show
  // "Bot Hard #2" instead.
  const displayPlayers = withBotDisplayNames(view.players, t)
  const isParticipant = view.players.some(p => p.id === player.id)
  const isSpectator = !isParticipant
  const isOwner = !isSpectator && ownerId === player.id
  // Every game needs at least two seats filled, and some need more.
  const minPlayers = Math.max(2, gameInfo?.min_players ?? 2)
  // Until the game's minimum is known, do not offer a start the server may refuse.
  const canStart = isOwner && gameInfo !== null && view.players.length >= minPlayers
  const gameName = t(`lobby.gameNames.${room.game_id}`, {
    defaultValue: gameInfo?.name ?? room.game_id,
  })
  const isPrivate = settings.room_visibility === 'private'
  const hasOpenSlot = view.players.length < room.max_players

  const visibleDescriptors = settingDescriptors.filter(s => {
    if (s.key === 'first_mover_seat') return settings.first_mover_policy === 'fixed'
    return true
  })

  const hasSettings = visibleDescriptors.length > 0

  const showBotButton = isOwner && gameHasBotAdapter && botProfiles.length > 0
  // The server seats a new bot at the lowest free seat, and bots are
  // numbered by seat, so preview the number it will get there.
  const takenSeats = new Set(view.players.map((p, i) => p.seat ?? i))
  let freeSeat = 0
  while (takenSeats.has(freeSeat)) freeSeat++
  const nextBotNumber =
    botNumbers([
      ...view.players,
      { id: '__next_bot__', username: '', is_bot: true, seat: freeSeat },
    ]).get('__next_bot__') ?? 1

  const toolbarItems = [
    {
      id: 'settings' as const,
      label: t('room.settings'),
      icon: SettingsIcon,
      visible: hasSettings,
      group: isOwner ? ('host' as const) : ('room' as const),
    },
    {
      id: 'bot' as const,
      label: t('room.addBot'),
      icon: BotIcon,
      visible: showBotButton,
      disabled: !hasOpenSlot,
      disabledReason: t('room.roomFull'),
      group: 'host' as const,
    },
    {
      id: 'invite' as const,
      label: t('room.inviteCode'),
      icon: InviteIcon,
      visible: isParticipant,
    },
    { id: 'chat' as const, label: t('room.chat'), icon: ChatIcon, visible: true },
  ]

  const popoverContent = (() => {
    switch (activePopover) {
      case 'settings':
        return (
          <RoomSettings
            roomId={roomId}
            isOwner={isOwner}
            descriptors={visibleDescriptors}
            values={settings}
            onSettingChange={handleSettingChange}
          />
        )
      case 'bot':
        return (
          <BotSection
            profiles={botProfiles}
            selectedProfile={selectedProfile}
            onSelectProfile={setSelectedProfile}
            onAdd={handleAddBot}
            adding={addingBot}
            error={botError}
            nextBotNumber={nextBotNumber}
          />
        )
      case 'invite':
        return <InviteCode code={room.code} isPrivate={isPrivate} />
      case 'chat':
        return (
          <ChatPopover
            roomId={roomId}
            mutedIds={mutedIds}
            muteAll={muteAll}
            onMute={handleMute}
            onUnmute={handleUnmute}
            onMuteAll={handleMuteAll}
            onUnmuteAll={handleUnmuteAll}
            roomPlayers={displayPlayers}
          />
        )
      default:
        return null
    }
  })()

  return (
    <div className={`${styles.root} page-enter`} {...testAttr('socket-status', socketStatus)}>
      <ConnectionBanner status={socketStatus} />

      <div className={styles.panel}>
        <header className={styles.header}>
          <div className={styles.titleBlock}>
            <p className={styles.gameLabel} {...testId('room-game')}>
              <span className={styles.gameName}>{gameName}</span>
              {gameInfo && (
                <span className={styles.gamePlayers}>
                  {formatPlayerCount(t, gameInfo.min_players, gameInfo.max_players)}
                </span>
              )}
            </p>
            <h1 {...testId('room-code')} className={styles.code}>
              {room.code}
            </h1>
          </div>
          <div className={styles.headerBadges}>
            <span className='badge badge-amber'>{t('room.waiting')}</span>
            {isSpectator && <span className='badge badge-muted'>{t('room.spectating')}</span>}
          </div>
        </header>

        <RoomToolbar
          items={toolbarItems}
          activePopover={activePopover}
          onToggle={togglePopover}
          groupLabels={{ room: t('room.roomTools'), host: t('room.hostControls') }}
        >
          {popoverContent}
        </RoomToolbar>

        <PlayerList
          players={displayPlayers}
          maxPlayers={room.max_players}
          ownerId={ownerId}
          currentPlayerId={player.id}
          isOwner={isOwner}
          mutedIds={mutedIds}
          spectatorCount={spectatorCount}
          removingBotId={removingBotId}
          onMute={handleMute}
          onUnmute={handleUnmute}
          onRemoveBot={handleRemoveBot}
          onAddBot={showBotButton && hasOpenSlot ? () => setActivePopover('bot') : undefined}
        />

        <RoomActions
          isSpectator={isSpectator}
          isOwner={isOwner}
          canStart={canStart}
          starting={starting}
          startError={startError}
          playersNeeded={minPlayers - view.players.length}
          onStart={handleStart}
          onLeave={handleLeave}
        />
      </div>
    </div>
  )
}
