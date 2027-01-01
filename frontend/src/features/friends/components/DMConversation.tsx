import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  type DmHistory,
  mergeDmHistory,
  prependEarlierDms,
  toDmHistory,
} from '@/features/friends/dmMessages'
import { dm } from '@/features/room/api'
import { CHAT_MESSAGE_MAX, sendableText } from '@/features/room/chatText'
import { useBlockPlayer } from '@/hooks/useBlockPlayer'
import { useChatEnabled } from '@/hooks/useChatEnabled'
import { keys } from '@/lib/queryClient'
import type { DirectMessage } from '@/lib/schema-generated.zod'
import { playUiSound } from '@/lib/sfx'
import { useSocketStore } from '@/stores/socketStore'
import { useAppStore } from '@/stores/store'
import { Avatar, type AvatarSpec } from '@/ui/avatar'
import { ConfirmDialog } from '@/ui/confirm'
import { EmojiPickerButton, useInsertAtCaret } from '@/ui/emoji'
import { GifImage, GifPickerButton } from '@/ui/gif'
import { Icon } from '@/ui/icons'
import { Menu, MenuItem } from '@/ui/popover'
import { useToast } from '@/ui/Toast'
import { catchToAppError } from '@/utils/errors'
import { testId } from '@/utils/testId'
import styles from './DMConversation.module.css'

interface DMConversationProps {
  otherPlayerId: string
  otherUsername: string
  /**
   * The other player's avatar from the conversation list (`null` when the
   * list carried none). Omitted when the conversation was opened from
   * outside the list; the header then loads it from the profile.
   */
  otherAvatar?: AvatarSpec | null
  /** Id for the username heading, so a containing dialog can be labelled by it. */
  titleId?: string
  onBack: () => void
  /** Runs when the avatar or name link opens the profile (closes the inbox). */
  onOpenProfile?: () => void
}

export function DMConversation({
  otherPlayerId,
  otherUsername,
  otherAvatar,
  onBack,
  onOpenProfile,
  titleId,
}: DMConversationProps) {
  const { t } = useTranslation()
  const player = useAppStore(s => s.player)!
  const gateway = useSocketStore(s => s.gateway)
  const toast = useToast()
  const qc = useQueryClient()
  const chatEnabled = useChatEnabled()
  const [text, setText] = useState('')
  const listRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const insertEmoji = useInsertAtCaret(inputRef, text, setText, CHAT_MESSAGE_MAX)
  const { block, isBlocked, blockPending } = useBlockPlayer()
  const blocked = isBlocked(otherPlayerId)
  const [confirmBlock, setConfirmBlock] = useState(false)
  const backRef = useRef<HTMLButtonElement>(null)

  // Blocking unmounts the options menu that held focus: keep keyboard users
  // in the conversation instead of dropping them on <body>.
  useEffect(() => {
    const active = document.activeElement
    if (blocked && (!active || active === document.body)) backRef.current?.focus()
  }, [blocked])

  const historyKey = keys.dmHistory(player.id, otherPlayerId)
  // The refetch merges into the cache instead of replacing it, so older
  // pages loaded with "load earlier" survive the 10 s poll.
  const { data: history } = useQuery({
    queryKey: historyKey,
    queryFn: async () =>
      mergeDmHistory(
        toDmHistory(await dm.history(player.id, otherPlayerId)),
        qc.getQueryData<DmHistory>(historyKey),
      ),
    refetchInterval: 10_000,
  })
  const safeMessages = history?.items ?? []
  const hasEarlier = history?.has_more ?? false

  // Set when an older page lands: the list keeps the reader's place (its
  // distance from the bottom) instead of jumping to the newest message.
  // Keyed by the oldest message the page brought, so a stale anchor never
  // applies later.
  const earlierAnchor = useRef<{ oldestId: string; fromBottom: number } | null>(null)

  const loadEarlier = useMutation({
    mutationFn: (before: string) => dm.history(player.id, otherPlayerId, { before }),
    onSuccess: page => {
      const cached = qc.getQueryData<DmHistory>(historyKey)
      const next = prependEarlierDms(toDmHistory(page), cached)
      const list = listRef.current
      const oldest = next.items[0]
      // An empty page (the previous one was exactly the oldest) changes
      // nothing to anchor to: the effect would not run and the anchor would
      // linger until the next message.
      const grew = !!oldest && oldest.message_id !== cached?.items[0]?.message_id
      earlierAnchor.current =
        list && grew
          ? { oldestId: oldest.message_id, fromBottom: list.scrollHeight - list.scrollTop }
          : null
      qc.setQueryData<DmHistory>(historyKey, next)
    },
    onError: e => toast.showError(catchToAppError(e)),
  })

  // Keep the newest message in view as messages arrive; after loading
  // earlier messages, keep the reader's place instead.
  const messageCount = safeMessages.length
  const oldestId = safeMessages[0]?.message_id
  const shownCount = useRef(-1)
  useLayoutEffect(() => {
    const list = listRef.current
    const anchor = earlierAnchor.current
    const grew = messageCount !== shownCount.current
    shownCount.current = messageCount
    if (!list) return
    if (anchor && anchor.oldestId === oldestId) {
      earlierAnchor.current = null
      list.scrollTop = list.scrollHeight - anchor.fromBottom
    } else if (grew) {
      list.scrollTop = list.scrollHeight
    }
  }, [messageCount, oldestId])

  // Listen for real-time DMs
  useEffect(() => {
    if (!gateway) {
      return
    }
    const off = gateway.on(event => {
      if (event.type === 'dm_received' && event.payload.from === otherPlayerId) {
        playUiSound('chat_receive')
        qc.invalidateQueries({ queryKey: keys.dmHistory(player.id, otherPlayerId) })
        qc.invalidateQueries({ queryKey: keys.dmUnread(player.id) })
        qc.invalidateQueries({ queryKey: keys.dmConversations(player.id) })
      }
    })
    return () => off()
  }, [gateway, otherPlayerId, player.id, qc])

  // Mark the conversation read once its history has loaded, and again when
  // a message from the other player shows up unread. One request clears
  // every unread message of the conversation on the server, not just the
  // loaded ones, so the unread badge clears however many there were.
  // Waiting for the history makes the first load and the open one request.
  // Ids count as marked only once a request succeeded, so a failed one is
  // retried with the next unread message.
  const historyLoaded = history !== undefined
  const unreadKey = safeMessages
    .filter(m => m.sender_id !== player.id && !m.read_at)
    .map(m => m.message_id)
    .join(',')
  const markedRead = useRef<{ otherId: string; ids: Set<string> } | null>(null)
  useEffect(() => {
    if (!historyLoaded) return
    const ids = unreadKey ? unreadKey.split(',') : []
    const marked = () => (markedRead.current?.otherId === otherPlayerId ? markedRead.current : null)
    const prev = marked()
    if (prev && ids.every(id => prev.ids.has(id))) return
    dm.markConversationRead(player.id, otherPlayerId)
      .then(() => {
        markedRead.current = {
          otherId: otherPlayerId,
          ids: new Set([...(marked()?.ids ?? []), ...ids]),
        }
        qc.invalidateQueries({ queryKey: keys.dmUnread(player.id) })
        qc.invalidateQueries({ queryKey: keys.dmConversations(player.id) })
      })
      .catch(() => {})
  }, [historyLoaded, unreadKey, otherPlayerId, player.id, qc])

  const sendMut = useMutation({
    mutationFn: (message: string | { gif_id: string }) =>
      dm.send(player.id, otherPlayerId, message),
    // A GIF send leaves the draft alone.
    onSuccess: (_msg, message) => {
      playUiSound('dm_send')
      if (typeof message === 'string') setText('')
    },
    onError: e => toast.showError(catchToAppError(e)),
    onSettled: () => {
      qc.invalidateQueries({ queryKey: keys.dmHistory(player.id, otherPlayerId) })
      qc.invalidateQueries({ queryKey: keys.dmConversations(player.id) })
    },
  })

  function handleSend(e: React.FormEvent) {
    e.preventDefault()
    const message = sendableText(text)
    if (!message) return
    sendMut.mutate(message)
  }

  return (
    <div className={styles.root}>
      <div className={styles.header}>
        <button
          type='button'
          ref={backRef}
          className={styles.iconBtn}
          {...testId('dm-back-btn')}
          onClick={onBack}
          aria-label={t('dm.back')}
          title={t('dm.back')}
        >
          <Icon name='chevron-left' />
        </button>
        <Link
          to='/profile/$playerId'
          params={{ playerId: otherPlayerId }}
          className={styles.profileLink}
          title={t('friends.viewProfile', { username: otherUsername })}
          onClick={e => {
            // A modified or middle click opens a new tab: keep the panel.
            if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
            onOpenProfile?.()
          }}
          {...testId('dm-profile-link')}
        >
          <Avatar playerId={otherPlayerId} spec={otherAvatar} size='sm' />
          <span className={styles.username} id={titleId}>
            {otherUsername}
          </span>
        </Link>
        {!blocked && (
          <Menu
            trigger={<Icon name='more' />}
            label={t('dm.options', { username: otherUsername })}
            triggerClassName={styles.iconBtn}
            testId='dm-menu'
          >
            <MenuItem
              danger={true}
              onClick={() => setConfirmBlock(true)}
              disabled={blockPending}
              testId='dm-block-btn'
            >
              <Icon name='block' />
              {t('profile.block')}
            </MenuItem>
          </Menu>
        )}
      </div>

      <div
        className={styles.messages}
        ref={listRef}
        role='log'
        aria-live='polite'
        aria-label={t('dm.conversationWith', { username: otherUsername })}
      >
        {hasEarlier && safeMessages.length > 0 && (
          <button
            type='button'
            className={`btn btn-ghost btn-sm ${styles.loadEarlier}`}
            onClick={() => loadEarlier.mutate(safeMessages[0].message_id)}
            disabled={loadEarlier.isPending}
            {...testId('dm-load-earlier')}
          >
            {loadEarlier.isPending ? t('dm.loadingEarlier') : t('dm.loadEarlier')}
          </button>
        )}
        {safeMessages.length === 0 ? (
          <p className={styles.empty}>{t('dm.empty')}</p>
        ) : (
          safeMessages.map((msg: DirectMessage) => (
            <div
              key={msg.message_id}
              {...testId(`dm-message-${msg.message_id}`)}
              className={`${styles.bubble} ${msg.sender_id === player.id ? styles.mine : styles.theirs}`}
            >
              {msg.gif ? (
                <div className={styles.gif}>
                  <GifImage gif={msg.gif} interactive={true} />
                </div>
              ) : (
                <p className={styles.text}>{msg.content}</p>
              )}
              <time className={styles.time}>{formatTime(msg.timestamp)}</time>
            </div>
          ))
        )}
      </div>

      {chatEnabled ? (
        <form className={styles.inputRow} onSubmit={handleSend}>
          <input
            ref={inputRef}
            className={styles.input}
            {...testId('dm-input')}
            aria-label={t('dm.inputLabel')}
            value={text}
            onChange={e => setText(e.target.value)}
            maxLength={CHAT_MESSAGE_MAX}
            placeholder={t('dm.placeholder')}
            disabled={sendMut.isPending}
          />
          <EmojiPickerButton
            onSelect={insertEmoji}
            testId='dm-emoji-btn'
            disabled={sendMut.isPending}
          />
          <GifPickerButton
            onSelect={gif => sendMut.mutate({ gif_id: gif.id })}
            testId='dm-gif-btn'
            disabled={sendMut.isPending}
          />
          <button
            className='btn btn-primary btn-sm'
            {...testId('dm-send-btn')}
            // The send plays dm_send on success; a click sound too would double it.
            data-no-button-sound={true}
            type='submit'
            disabled={sendMut.isPending || !sendableText(text)}
          >
            {t('dm.send')}
          </button>
        </form>
      ) : (
        <div className={styles.pausedRow} role='status' {...testId('dm-paused')}>
          {t('dm.paused')}
        </div>
      )}

      {confirmBlock && (
        <ConfirmDialog
          title={t('friends.blockTitle', { username: otherUsername })}
          message={<p>{t('dm.blockBody', { username: otherUsername })}</p>}
          confirmLabel={t('profile.block')}
          onConfirm={() => {
            setConfirmBlock(false)
            block({
              targetId: otherPlayerId,
              username: otherUsername,
              avatar: otherAvatar ?? undefined,
            })
          }}
          onCancel={() => setConfirmBlock(false)}
          testId='dm-block-dialog'
        />
      )}
    </div>
  )
}

function formatTime(iso: string): string {
  const d = new Date(iso)
  return d.toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit', hour12: false })
}
