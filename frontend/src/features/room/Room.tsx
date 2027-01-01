import { useNavigate } from '@tanstack/react-router'
import { useCallback, useEffect, useId, useRef, useState } from 'react'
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
import { RoomHeader } from './components/RoomHeader'
import { RoomPanel } from './components/RoomPanel'
import { RoomSettings } from './components/RoomSettings'
import {
  BotIcon,
  ChatIcon,
  InviteIcon,
  type PanelId,
  RoomToolbar,
  SettingsIcon,
} from './components/RoomToolbar'
import { SettingsSummary } from './components/SettingsSummary'
import styles from './Room.module.css'
import { isSeated } from './seated'
import { localizeSetting } from './settingText'
import { useCompactLayout } from './useCompactLayout'

/** Settings that only matter with other players at the table. */
const SOLO_HIDDEN_SETTINGS = new Set([
  'first_mover_policy',
  'first_mover_seat',
  'rematch_first_mover_policy',
])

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
  const [panelState, setActivePopover] = useState<PanelId | null>(null)
  // The control that opened the panel; keyboard closes return focus to it.
  const panelTriggerRef = useRef<HTMLElement | null>(null)
  const panelId = useId()
  const compact = useCompactLayout()
  // Chat only opens as a panel in the stacked layout; on wide screens it is
  // docked. Derived, so a resize never mounts the chat twice.
  const activePopover = !compact && panelState === 'chat' ? null : panelState
  const activePopoverRef = useRef(activePopover)
  activePopoverRef.current = activePopover

  // --- Bot state --------------------------------------------------------------
  const [botProfiles, setBotProfiles] = useState<BotProfile[]>([])
  const [selectedProfile, setSelectedProfile] = useState('medium')
  const [addingBot, setAddingBot] = useState(false)
  // Index (among the empty seats) of the seat an add started from.
  const [addingSeatIndex, setAddingSeatIndex] = useState<number | null>(null)
  // Bumped after a seat add was applied to the view: moves focus off the
  // seat that just filled (see the effect below).
  const [seatFocusTick, setSeatFocusTick] = useState(0)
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

  // Room fetches overlap (mount, socket connect, room_subscribed, roster
  // events) and can resolve out of order: only a response newer than the last
  // applied one may replace the view.
  const refreshSeqRef = useRef(0)
  const appliedSeqRef = useRef(0)

  const refresh = useCallback(() => {
    const seq = ++refreshSeqRef.current
    const startedAtRev = useRoomStore.getState().settingsRev
    return rooms
      .get(roomId)
      .then(v => {
        // A response for the previous room (the route keeps this component
        // mounted across room ids) must not land on the new one.
        if (seq < appliedSeqRef.current || v.room.id !== roomId) return
        appliedSeqRef.current = seq
        useRoomStore.getState().applyView(v, startedAtRev)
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

  // After a bot was added from an empty seat, the seat that held focus may be
  // gone: move focus to the first empty seat still there, else to the toolbar
  // button. Focus that is already somewhere real is left alone.
  useEffect(() => {
    if (seatFocusTick === 0) return
    const active = document.activeElement
    if (active && active !== document.body && active.isConnected) return
    const target =
      document.querySelector<HTMLElement>('[data-empty-seat] [aria-haspopup="menu"]') ??
      document.querySelector<HTMLElement>('[data-panel="bot"]')
    target?.focus()
  }, [seatFocusTick])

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
    const spectator = !isSeated(view, player.id)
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
      // A reconnect (a gateway restart, a dropped network) may have missed
      // room events: refetch the view, which also catches a game that started.
      // Again once the subscription is back, for events sent in between.
      if (event.type === 'ws_connected' || event.type === 'room_subscribed') refreshRef.current()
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
      // Only close the add-bot panel, not one the host opened meanwhile.
      if (activePopoverRef.current === 'bot') {
        // The panel opens from the toolbar, but keep focus off a trigger that
        // the new bot may unmount: hand it to the toolbar button.
        panelTriggerRef.current = null
        closePanel(true)
      }
    }
    setAddingBot(false)
  }

  // Adds a bot the way the panel does (the server seats it at the lowest
  // free seat) without touching the panel's state.
  async function handleAddSeatBot(profile: string, seatIndex: number) {
    setAddingSeatIndex(seatIndex)
    const [err] = await bots
      .add(roomId, player.id, profile)
      .then(p => ok(p))
      .catch(e => error(catchToAppError(e)))
    if (err) {
      toast.showError(err)
    } else {
      // The seat the menu opened from fills and unmounts with the refreshed
      // view, and focus would fall to <body> with it.
      await refreshRef.current()
      setSeatFocusTick(n => n + 1)
    }
    setAddingSeatIndex(null)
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

  function openPanel(id: PanelId, trigger: HTMLElement) {
    panelTriggerRef.current = trigger
    setActivePopover(id)
  }

  function togglePanel(id: PanelId, trigger: HTMLElement) {
    if (activePopover === id) closePanel(true)
    else openPanel(id, trigger)
  }

  const closePanel = useCallback((returnFocus: boolean) => {
    const id = activePopoverRef.current
    setActivePopover(null)
    if (!returnFocus || !id) return
    // The opener can be gone (an empty seat that a bot just filled); fall
    // back to the panel's toolbar button.
    const trigger = panelTriggerRef.current
    const target = trigger?.isConnected
      ? trigger
      : document.querySelector<HTMLElement>(`[data-panel="${id}"]`)
    target?.focus()
  }, [])

  // Forget a chat panel left open when the screen widens.
  useEffect(() => {
    if (!compact && panelState === 'chat') setActivePopover(null)
  }, [compact, panelState])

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
  const isParticipant = isSeated(view, player.id)
  const isSpectator = !isParticipant
  const isOwner = !isSpectator && ownerId === player.id
  // A solo room is created with one seat (max_players 1): nobody can join it,
  // so it has no invite, no bots and no first mover choice, and one seat starts.
  const isSolo = room.max_players === 1
  // Every table needs at least two seats filled, and some need more.
  const minPlayers = isSolo ? 1 : Math.max(2, gameInfo?.min_players ?? 2)
  // Until the game's minimum is known, do not offer a start the server may refuse.
  // A solo room's minimum does not depend on the game list.
  const canStart = isOwner && (isSolo || gameInfo !== null) && view.players.length >= minPlayers
  const gameName = t(`lobby.gameNames.${room.game_id}`, {
    defaultValue: gameInfo?.name ?? room.game_id,
  })
  const isPrivate = settings.room_visibility === 'private'
  const hasOpenSlot = view.players.length < room.max_players

  const visibleDescriptors = settingDescriptors
    .map(s => localizeSetting(t, room.game_id, s))
    .filter(s => {
      if (isSolo && SOLO_HIDDEN_SETTINGS.has(s.key)) return false
      if (s.key === 'first_mover_seat') return settings.first_mover_policy === 'fixed'
      return true
    })
    // A solo room is never listed, so visibility only decides who may watch.
    .map(s =>
      isSolo && s.key === 'room_visibility'
        ? {
            ...s,
            label: t('room.soloVisibilityLabel'),
            description: t('room.soloVisibilityHint'),
          }
        : s,
    )

  const hasSettings = visibleDescriptors.length > 0

  const showBotButton = isOwner && !isSolo && gameHasBotAdapter && botProfiles.length > 0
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
      id: 'invite' as const,
      label: t('room.invite'),
      icon: InviteIcon,
      visible: isParticipant && !isSolo,
    },
    {
      id: 'settings' as const,
      label: t('room.settings'),
      icon: SettingsIcon,
      visible: hasSettings,
      hostOnly: isOwner,
    },
    {
      id: 'bot' as const,
      label: t('room.addBot'),
      icon: BotIcon,
      visible: showBotButton,
      disabled: !hasOpenSlot,
      disabledReason: t('room.roomFull'),
      hostOnly: true,
    },
    { id: 'chat' as const, label: t('room.chat'), icon: ChatIcon, visible: compact },
  ]

  const panelTitles: Record<PanelId, string> = {
    settings: t('room.gameSettings'),
    bot: t('room.addBot'),
    invite: t('room.invitePlayers'),
    chat: t('room.roomChat'),
  }

  const chatProps = {
    roomId,
    mutedIds,
    muteAll,
    onMute: handleMute,
    onUnmute: handleUnmute,
    onMuteAll: handleMuteAll,
    onUnmuteAll: handleUnmuteAll,
    roomPlayers: displayPlayers,
  }

  const panelContent = (() => {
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
            gameId={room.game_id}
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
        return <ChatPopover {...chatProps} />
      default:
        return null
    }
  })()

  return (
    <div className={styles.root} data-room-page='' {...testAttr('socket-status', socketStatus)}>
      <ConnectionBanner status={socketStatus} />

      <div className={styles.frame}>
        <RoomHeader
          gameName={gameName}
          playerRange={
            isSolo
              ? formatPlayerCount(t, 1, 1)
              : gameInfo
                ? formatPlayerCount(t, gameInfo.min_players, gameInfo.max_players)
                : null
          }
          code={room.code}
          isPrivate={isPrivate}
          isCooperative={gameInfo?.cooperative === true}
          isSolo={isSolo}
          isSpectator={isSpectator}
        />

        <div className={styles.workspace}>
          <div className={styles.main}>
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
              seatBots={
                showBotButton && hasOpenSlot
                  ? {
                      profiles: botProfiles,
                      gameId: room.game_id,
                      addingIndex: addingSeatIndex,
                      onAddBot: handleAddSeatBot,
                    }
                  : undefined
              }
              toolbar={
                <RoomToolbar
                  items={toolbarItems}
                  activePopover={activePopover}
                  onToggle={togglePanel}
                  panelId={panelId}
                  label={t('room.roomTools')}
                />
              }
            />

            <RoomActions
              isSpectator={isSpectator}
              isOwner={isOwner}
              isSolo={isSolo}
              canStart={canStart}
              starting={starting}
              startError={startError}
              playersNeeded={minPlayers - view.players.length}
              onStart={handleStart}
              onLeave={handleLeave}
            />
          </div>

          <aside className={styles.aside} {...testId('room-aside')}>
            <SettingsSummary descriptors={visibleDescriptors} values={settings} />
            {!compact && (
              <div className={styles.chatDock}>
                <ChatPopover {...chatProps} docked={true} />
              </div>
            )}
            {activePopover && (
              <RoomPanel
                id={panelId}
                title={panelTitles[activePopover]}
                onClose={closePanel}
                modal={compact}
              >
                {panelContent}
              </RoomPanel>
            )}
          </aside>
        </div>
      </div>
    </div>
  )
}
