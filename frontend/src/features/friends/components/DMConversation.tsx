import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { dm } from '@/features/room/api'
import { useBlockPlayer } from '@/hooks/useBlockPlayer'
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
  const [text, setText] = useState('')
  const listRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const insertEmoji = useInsertAtCaret(inputRef, text, setText)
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

  const { data: messages = [] } = useQuery({
    queryKey: keys.dmHistory(player.id, otherPlayerId),
    queryFn: () => dm.history(player.id, otherPlayerId),
    refetchInterval: 10_000,
  })

  const safeMessages = messages ?? []

  // Auto-scroll to bottom
  useEffect(() => {
    if (listRef.current) {
      listRef.current.scrollTop = listRef.current.scrollHeight
    }
  }, [])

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

  // Mark unread as read on open
  useEffect(() => {
    let marked = false
    for (const msg of safeMessages) {
      if (msg.sender_id !== player.id && !msg.read_at) {
        dm.markRead(player.id, msg.message_id).catch(() => {})
        marked = true
      }
    }
    if (marked) {
      qc.invalidateQueries({ queryKey: keys.dmUnread(player.id) })
      qc.invalidateQueries({ queryKey: keys.dmConversations(player.id) })
    }
  }, [safeMessages, player.id, qc.invalidateQueries])

  const sendMut = useMutation({
    mutationFn: (message: string | { gif_id: string }) =>
      dm.send(player.id, otherPlayerId, message),
    // A GIF send leaves the draft alone.
    onSuccess: (_msg, message) => {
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
    const trimmed = text.trim()
    if (!trimmed) {
      return
    }
    sendMut.mutate(trimmed)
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

      <form className={styles.inputRow} onSubmit={handleSend}>
        <input
          ref={inputRef}
          className={styles.input}
          {...testId('dm-input')}
          aria-label={t('dm.inputLabel')}
          value={text}
          onChange={e => setText(e.target.value)}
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
          type='submit'
          disabled={sendMut.isPending || !text.trim()}
        >
          {t('dm.send')}
        </button>
      </form>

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
