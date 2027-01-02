import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Fragment, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { mutes, rooms } from '@/features/room/api'
import { CHAT_MESSAGE_MAX, sendableText } from '@/features/room/chatText'
import {
  appendRoomMessage,
  mergeRoomMessages,
  prependEarlierPage,
} from '@/features/room/roomMessages'
import { useChatEnabled } from '@/hooks/useChatEnabled'
import { keys } from '@/lib/queryClient'
import type { GetRoomMessagesResponse, RoomMessage, RoomPlayer } from '@/lib/schema-generated.zod'
import { playUiSound } from '@/lib/sfx'
import { useSocketStore } from '@/stores/socketStore'
import { useAppStore } from '@/stores/store'
import { Avatar, type AvatarSpec } from '@/ui/avatar'
import { EmojiPickerButton, useInsertAtCaret } from '@/ui/emoji'
import { GifImage, GifPickerButton } from '@/ui/gif'
import { Icon } from '@/ui/icons'
import { useToast } from '@/ui/Toast'
import { catchToAppError } from '@/utils/errors'
import { testId } from '@/utils/testId'
import styles from './ChatPopover.module.css'

interface Props {
  roomId: string
  mutedIds: Set<string>
  muteAll: boolean
  onMute: (playerId: string) => void
  onUnmute: (playerId: string) => void
  onMuteAll: () => void
  onUnmuteAll: () => void
  roomPlayers: RoomPlayer[]
  /** Docked in the side column: fills its container and keeps its own header. */
  docked?: boolean
}

interface SystemMessage {
  id: string
  text: string
  /** Last chat message when this one was added; it renders right after it. */
  afterId: string | null
}

let sysId = 0
function nextSysId() {
  return `sys-${++sysId}`
}

export function ChatPopover({
  roomId,
  mutedIds,
  muteAll,
  onMute,
  onUnmute,
  onMuteAll,
  onUnmuteAll,
  roomPlayers,
  docked = false,
}: Props) {
  const { t } = useTranslation()
  const player = useAppStore(s => s.player)!
  const gateway = useSocketStore(s => s.gateway)
  const qc = useQueryClient()
  const toast = useToast()
  const chatEnabled = useChatEnabled()

  const [draft, setDraft] = useState('')
  const [systemMessages, setSystemMessages] = useState<SystemMessage[]>([])
  const messagesRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const insertEmoji = useInsertAtCaret(inputRef, draft, setDraft, CHAT_MESSAGE_MAX)

  const { data: blockedList = [] } = useQuery({
    queryKey: keys.mutes(player.id),
    queryFn: () => mutes.list(player.id),
    staleTime: 60_000,
  })
  const blockedIds = new Set(blockedList.map(m => m.muted_id))

  const blockMutation = useMutation({
    mutationFn: (targetId: string) => mutes.mute(player.id, targetId),
    onError: e => toast.showError(catchToAppError(e)),
    onSettled: () => qc.invalidateQueries({ queryKey: keys.mutes(player.id) }),
  })

  const unblockMutation = useMutation({
    mutationFn: (targetId: string) => mutes.unmute(player.id, targetId),
    onError: e => toast.showError(catchToAppError(e)),
    onSettled: () => qc.invalidateQueries({ queryKey: keys.mutes(player.id) }),
  })

  const { data: messagesData } = useQuery({
    queryKey: keys.roomMessages(roomId),
    queryFn: async () =>
      mergeRoomMessages(
        await rooms.messages(roomId),
        qc.getQueryData<GetRoomMessagesResponse>(keys.roomMessages(roomId)),
      ),
    refetchInterval: 30_000,
    // No live events reach a closed chat sheet: reopening must not show a
    // cached history that missed them.
    refetchOnMount: 'always',
  })
  const messages = messagesData?.items ?? []
  const hasEarlier = messagesData?.has_more ?? false

  // Set when an older page lands: the list keeps the reader's place (its
  // distance from the bottom) instead of jumping to the newest line. Keyed by
  // the oldest message the page brought (the cache stores a structurally
  // shared copy, so object identity would never match), so a stale anchor
  // never applies later.
  const earlierAnchor = useRef<{ oldestId: string; fromBottom: number } | null>(null)

  const loadEarlier = useMutation({
    mutationFn: (before: string) => rooms.messages(roomId, { before }),
    onSuccess: page => {
      const queryKey = keys.roomMessages(roomId)
      const next = prependEarlierPage(page, qc.getQueryData<GetRoomMessagesResponse>(queryKey))
      const list = messagesRef.current
      const oldest = next.items[0]
      earlierAnchor.current =
        list && oldest
          ? { oldestId: oldest.message_id, fromBottom: list.scrollHeight - list.scrollTop }
          : null
      qc.setQueryData<GetRoomMessagesResponse>(queryKey, next)
    },
    onError: e => toast.showError(catchToAppError(e)),
  })

  useEffect(() => {
    if (!gateway) return
    const off = gateway.on(event => {
      // Messages sent before the room subscription was active (right after a
      // join, or while reconnecting) never reach this socket: refetch the
      // history once the gateway confirms the subscription. Cancel first: a
      // refetch joins an in-flight first fetch instead of restarting it, and
      // that fetch may have read the history before such a message.
      // Spectators cannot read the history.
      if (
        event.type === 'room_subscribed' &&
        event.payload.room_id === roomId &&
        !event.payload.spectator
      ) {
        const queryKey = keys.roomMessages(roomId)
        void qc.cancelQueries({ queryKey }).then(() => qc.refetchQueries({ queryKey }))
      }
      if (event.type === 'chat_message') {
        const msg = event.payload
        if (msg.player_id !== player.id) playUiSound('chat_receive')
        qc.setQueryData<GetRoomMessagesResponse>(keys.roomMessages(roomId), prev =>
          appendRoomMessage(prev, msg),
        )
      }
      if (event.type === 'chat_message_hidden') {
        const { message_id } = event.payload
        qc.setQueryData<GetRoomMessagesResponse>(keys.roomMessages(roomId), prev => {
          if (!prev) return prev
          return {
            ...prev,
            items: prev.items.map(m => (m.message_id === message_id ? { ...m, hidden: true } : m)),
          }
        })
      }
    })
    return () => off()
  }, [gateway, roomId, qc, player.id])

  // Auto-focus input when the chat opens as a panel. Docked chat is always on
  // screen and must not steal focus when the room loads.
  useEffect(() => {
    if (!docked) inputRef.current?.focus()
  }, [docked])

  const sendMessage = useMutation({
    mutationFn: (message: string | { gif_id: string }) =>
      rooms.sendMessage(roomId, player.id, message),
    onSuccess: (msg, message) => {
      // Show our own message from the POST response. The WS echo can arrive
      // later or not at all (the room subscription is set up asynchronously);
      // appendRoomMessage dedupes whichever of the two lands second.
      qc.setQueryData<GetRoomMessagesResponse>(keys.roomMessages(roomId), prev =>
        appendRoomMessage(prev, msg),
      )
      playUiSound('chat_send')
      // A GIF send leaves the draft alone.
      if (typeof message === 'string') setDraft('')
      inputRef.current?.focus()
    },
    onError: e => toast.showError(catchToAppError(e)),
  })

  function addSystemMessage(text: string) {
    const afterId = messages[messages.length - 1]?.message_id ?? null
    setSystemMessages(prev => [...prev, { id: nextSysId(), text, afterId }])
  }

  function resolvePlayer(username: string): RoomPlayer | undefined {
    return roomPlayers.find(p => p.username.toLowerCase() === username.toLowerCase())
  }

  function handleCommand(raw: string): boolean {
    const trimmed = raw.trim()
    if (!trimmed.startsWith('/')) return false

    const [cmd, ...args] = trimmed.slice(1).split(/\s+/)
    const username = args[0] ?? ''

    switch (cmd.toLowerCase()) {
      case 'help': {
        const helpText = [
          t('room.chatCmdMute'),
          t('room.chatCmdUnmute'),
          t('room.chatCmdMuteAll'),
          t('room.chatCmdUnmuteAll'),
          t('room.chatCmdBlock'),
          t('room.chatCmdUnblock'),
          t('room.chatCmdHelp'),
        ].join('\n')
        addSystemMessage(helpText)
        return true
      }
      case 'muteall':
        onMuteAll()
        addSystemMessage(t('room.chatSysMuteAll'))
        return true
      case 'unmuteall':
        onUnmuteAll()
        addSystemMessage(t('room.chatSysUnmuteAll'))
        return true
      case 'mute': {
        if (!username) {
          addSystemMessage(t('room.chatErrUsage', { cmd: '/mute <username>' }))
          return true
        }
        const target = resolvePlayer(username)
        if (!target) {
          addSystemMessage(t('room.chatErrNotFound', { name: username }))
          return true
        }
        if (target.id === player.id) {
          addSystemMessage(t('room.chatErrSelf', { action: 'mute' }))
          return true
        }
        onMute(target.id)
        addSystemMessage(t('room.chatSysMuted', { name: target.username }))
        return true
      }
      case 'unmute': {
        if (!username) {
          addSystemMessage(t('room.chatErrUsage', { cmd: '/unmute <username>' }))
          return true
        }
        const target = resolvePlayer(username)
        if (!target) {
          addSystemMessage(t('room.chatErrNotFound', { name: username }))
          return true
        }
        onUnmute(target.id)
        addSystemMessage(t('room.chatSysUnmuted', { name: target.username }))
        return true
      }
      case 'block': {
        if (!username) {
          addSystemMessage(t('room.chatErrUsage', { cmd: '/block <username>' }))
          return true
        }
        const target = resolvePlayer(username)
        if (!target) {
          addSystemMessage(t('room.chatErrNotFound', { name: username }))
          return true
        }
        if (target.id === player.id) {
          addSystemMessage(t('room.chatErrSelf', { action: 'block' }))
          return true
        }
        blockMutation.mutate(target.id)
        addSystemMessage(t('room.chatSysBlocked', { name: target.username }))
        return true
      }
      case 'unblock': {
        if (!username) {
          addSystemMessage(t('room.chatErrUsage', { cmd: '/unblock <username>' }))
          return true
        }
        const target = resolvePlayer(username)
        if (!target) {
          addSystemMessage(t('room.chatErrNotFound', { name: username }))
          return true
        }
        unblockMutation.mutate(target.id)
        addSystemMessage(t('room.chatSysUnblocked', { name: target.username }))
        return true
      }
      default:
        addSystemMessage(t('room.chatErrUnknown', { cmd }))
        return true
    }
  }

  function handleSend() {
    const content = sendableText(draft)
    if (!content || sendMessage.isPending) return
    if (handleCommand(content)) {
      setDraft('')
      return
    }
    sendMessage.mutate(content)
  }

  const visibleMessages = messages.filter(m => {
    if (m.hidden) return false
    if (m.player_id === player.id) return true
    if (muteAll) return false
    if (mutedIds.has(m.player_id)) return false
    if (blockedIds.has(m.player_id)) return false
    return true
  })

  // Keep the newest line in view. Scrolls the list itself rather than calling
  // scrollIntoView, which would also scroll the page around a docked chat.
  // After loading earlier messages, keep the reader's place instead.
  // System lines (command output) stay where they were written, between the
  // chat messages, instead of piling up under every later message.
  function systemAfter(id: string | null) {
    return systemMessages.filter(sm => sm.afterId === id)
  }
  function renderSystem(sm: SystemMessage) {
    return <SystemMessageBubble key={sm.id} text={sm.text} />
  }

  const lineCount = visibleMessages.length + systemMessages.length
  const oldestId = messages[0]?.message_id
  const shownLines = useRef(-1)
  useLayoutEffect(() => {
    const list = messagesRef.current
    const anchor = earlierAnchor.current
    const grew = lineCount !== shownLines.current
    shownLines.current = lineCount
    if (!list) return
    if (anchor && anchor.oldestId === oldestId) {
      earlierAnchor.current = null
      list.scrollTop = list.scrollHeight - anchor.fromBottom
    } else if (grew) {
      list.scrollTop = list.scrollHeight
    }
  }, [lineCount, oldestId])

  return (
    <div className={`${styles.chat} ${docked ? styles.docked : ''}`}>
      {docked && (
        <div className={styles.chatHeader}>
          <h2 className={styles.chatTitle}>{t('room.roomChat')}</h2>
          <span className={styles.chatCount}>{visibleMessages.length}</span>
        </div>
      )}

      <div
        ref={messagesRef}
        className={styles.messages}
        aria-live='polite'
        aria-relevant='additions'
      >
        {hasEarlier && messages.length > 0 && (
          <button
            type='button'
            className={`btn btn-ghost btn-sm ${styles.loadEarlier}`}
            onClick={() => loadEarlier.mutate(messages[0].message_id)}
            disabled={loadEarlier.isPending}
            {...testId('chat-load-earlier')}
          >
            {loadEarlier.isPending ? t('room.loadingEarlier') : t('room.loadEarlier')}
          </button>
        )}
        {visibleMessages.length === 0 && systemMessages.length === 0 ? (
          <p className={styles.empty}>{t('room.noMessages')}</p>
        ) : (
          <>
            {systemAfter(null).map(renderSystem)}
            {messages.map(msg => {
              const sender = roomPlayers.find(p => p.id === msg.player_id)
              return (
                <Fragment key={msg.message_id}>
                  {visibleMessages.includes(msg) && (
                    <ChatMessage
                      msg={msg}
                      isSelf={msg.player_id === player.id}
                      senderUsername={sender?.username}
                      senderAvatar={authorAvatar(msg, sender)}
                    />
                  )}
                  {systemAfter(msg.message_id).map(renderSystem)}
                </Fragment>
              )
            })}
            {systemMessages
              .filter(sm => sm.afterId !== null && !messages.some(m => m.message_id === sm.afterId))
              .map(renderSystem)}
          </>
        )}
      </div>

      {chatEnabled ? (
        <div className={styles.inputRow}>
          <input
            ref={inputRef}
            className={`input ${styles.input}`}
            aria-label='Chat message'
            placeholder={t('room.typeMessage')}
            value={draft}
            onChange={e => setDraft(e.target.value)}
            onKeyDown={e => e.key === 'Enter' && handleSend()}
            maxLength={CHAT_MESSAGE_MAX}
            {...testId('chat-input')}
          />
          <EmojiPickerButton onSelect={insertEmoji} testId='chat-emoji-btn' />
          <GifPickerButton
            onSelect={gif => sendMessage.mutate({ gif_id: gif.id })}
            testId='chat-gif-btn'
            disabled={sendMessage.isPending}
          />
          <button
            type='button'
            className={styles.sendBtn}
            onClick={handleSend}
            disabled={!sendableText(draft) || sendMessage.isPending}
            title={t('room.send')}
          >
            <Icon name='send' size='sm' />
          </button>
        </div>
      ) : (
        <div className={styles.pausedRow} role='status' {...testId('chat-paused')}>
          {t('room.chatPaused')}
        </div>
      )}
    </div>
  )
}

// --- ChatMessage -------------------------------------------------------------

/**
 * The author's avatar with no request: the one the message history carries,
 * else the one the room's player list carries (`null` = the list has none,
 * show the default). Live messages carry no avatar, but their authors are in
 * the room. Only an author found in neither (left the room, and the history
 * carried no avatar) is undefined, and the avatar loads from the profile.
 */
function authorAvatar(
  msg: RoomMessage,
  sender: RoomPlayer | undefined,
): AvatarSpec | null | undefined {
  if (msg.avatar) return msg.avatar
  if (sender) return sender.avatar ?? null
  return undefined
}

function ChatMessage({
  msg,
  isSelf,
  senderUsername,
  senderAvatar,
}: {
  msg: RoomMessage
  isSelf: boolean
  senderUsername?: string
  senderAvatar: AvatarSpec | null | undefined
}) {
  const time = msg.timestamp
    ? new Date(msg.timestamp).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
    : ''

  return (
    <div className={`${styles.message} ${isSelf ? styles.self : ''}`}>
      <div className={styles.messageMeta}>
        {!isSelf && <Avatar playerId={msg.player_id} spec={senderAvatar} size='xs' />}
        {!isSelf && senderUsername && <span className={styles.senderName}>{senderUsername}</span>}
        <span className={styles.messageTime}>{time}</span>
      </div>
      {msg.gif ? (
        <div className={styles.gifBubble} {...testId(`chat-gif-${msg.message_id}`)}>
          <GifImage gif={msg.gif} interactive={true} />
        </div>
      ) : (
        <div className={styles.messageBubble}>{msg.content}</div>
      )}
    </div>
  )
}

// --- SystemMessageBubble -----------------------------------------------------

function SystemMessageBubble({ text }: { text: string }) {
  return (
    <div className={styles.systemMessage}>
      {text.split('\n').map((line, i) => (
        <span key={i} className={styles.systemLine}>
          {line}
        </span>
      ))}
    </div>
  )
}
