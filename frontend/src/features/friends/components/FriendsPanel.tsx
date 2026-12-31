import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type Ref, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { friendGames, friends, players, presence } from '@/features/friends/api'
import { gameRegistry } from '@/features/lobby/api'
import { useBlockPlayer } from '@/hooks/useBlockPlayer'
import { keys } from '@/lib/queryClient'
import { useAppStore } from '@/stores/store'
import { Icon } from '@/ui/icons'
import { focusAnchor, type Placement, Popover, type PopoverAnchor } from '@/ui/popover'
import { useToast } from '@/ui/Toast'
import { catchToAppError } from '@/utils/errors'
import { testId } from '@/utils/testId'
import { FriendItem, type FriendPlaying } from './FriendItem'
import styles from './FriendsPanel.module.css'
import { PendingRequestItem } from './PendingRequestItem'

type Tab = 'friends' | 'pending'

/**
 * DOM id of the friends entry the panel hangs from: the floating button or
 * the header item, whichever the friends_entry setting shows (never both).
 */
export const FRIENDS_ANCHOR_ID = 'friends-entry-btn'

/** DOM id of the friends panel, for the entries' `aria-controls`. */
export const FRIENDS_PANEL_ID = 'friends-panel'

const defaultAnchor: PopoverAnchor = () => document.getElementById(FRIENDS_ANCHOR_ID)

interface FriendsPanelProps {
  onClose: () => void
  onOpenDM: (friendId: string) => void
  /** Element the panel hangs from. Defaults to the friends entry. */
  anchor?: PopoverAnchor
  /** Opens upward from the floating button, downward from the header. */
  placement?: Placement
  id?: string
}

export function FriendsPanel({
  onClose,
  onOpenDM,
  anchor = defaultAnchor,
  placement = 'top-start',
  id,
}: FriendsPanelProps) {
  const { t } = useTranslation()
  const player = useAppStore(s => s.player)!
  const toast = useToast()
  const qc = useQueryClient()
  const [tab, setTab] = useState<Tab>('friends')
  const [pendingId, setPendingId] = useState<string | null>(null)
  const [addUsername, setAddUsername] = useState('')
  const [addPending, setAddPending] = useState(false)

  const invalidate = () => {
    qc.invalidateQueries({ queryKey: keys.friends(player.id) })
    qc.invalidateQueries({ queryKey: keys.friendsPending(player.id) })
  }

  const { data: friendsList = [] } = useQuery({
    queryKey: keys.friends(player.id),
    queryFn: () => friends.list(player.id),
  })

  const { data: pendingList = [] } = useQuery({
    queryKey: keys.friendsPending(player.id),
    queryFn: () => friends.pending(player.id),
  })

  // Fetch online status for all friends
  const friendIds = (friendsList ?? []).map(f => f.friend_id)
  const { data: onlineMap = {} } = useQuery({
    queryKey: ['presence', ...friendIds],
    queryFn: () => presence.check(friendIds),
    enabled: friendIds.length > 0,
    refetchInterval: 15_000,
  })

  // Which friends are in a game, and which of those games may be watched.
  // The server leaves out friends who hide their online status.
  const gamesQuery = useQuery({
    queryKey: keys.friendGames(player.id),
    queryFn: () => friendGames.list(player.id),
    enabled: friendIds.length > 0,
    refetchInterval: 15_000,
  })
  // A failed refresh shows nobody as playing instead of keeping stale games
  // (and room ids) from the last good answer.
  const gamesList = gamesQuery.isError ? [] : (gamesQuery.data ?? [])
  const { data: gameInfos = [] } = useQuery({
    queryKey: keys.games(),
    queryFn: gameRegistry.list,
    enabled: gamesList.length > 0,
  })
  const playingMap = new Map<string, FriendPlaying>()
  for (const g of gamesList) {
    const info = gameInfos.find(i => i.id === g.game_id)
    playingMap.set(g.player_id, {
      gameName: t(`lobby.gameNames.${g.game_id}`, { defaultValue: info?.name ?? g.game_id }),
      roomId: g.watchable ? g.room_id : undefined,
    })
  }

  const safeFriends = friendsList ?? []
  const safePending = pendingList ?? []
  const pendingCount = safePending.length

  // A removed or blocked friend's row unmounts with focus on its menu
  // trigger, which drops focus to <body>. Keep keyboard users in the panel.
  const titleRef = useRef<HTMLHeadingElement>(null)
  // biome-ignore lint/correctness/useExhaustiveDependencies: re-checks when a row goes away
  useEffect(() => {
    const active = document.activeElement
    if (!active || active === document.body) titleRef.current?.focus({ preventScroll: true })
  }, [safeFriends.length, safePending.length])

  const acceptMut = useMutation({
    mutationFn: (requesterId: string) => friends.acceptRequest(player.id, requesterId),
    onError: e => toast.showError(catchToAppError(e)),
    onSettled: () => {
      invalidate()
      setPendingId(null)
    },
  })

  const declineMut = useMutation({
    mutationFn: (requesterId: string) => friends.declineRequest(player.id, requesterId),
    onError: e => toast.showError(catchToAppError(e)),
    onSettled: () => {
      invalidate()
      setPendingId(null)
    },
  })

  const removeMut = useMutation({
    mutationFn: (friendId: string) => friends.remove(player.id, friendId),
    onError: e => toast.showError(catchToAppError(e)),
    onSettled: () => {
      invalidate()
      setPendingId(null)
    },
  })

  const { block, blockPending } = useBlockPlayer()

  async function handleAddFriend(e: React.FormEvent) {
    e.preventDefault()
    const username = addUsername.trim()
    if (!username) {
      return
    }
    setAddPending(true)
    try {
      const found = await players.search(username)
      if (found.id === player.id) {
        toast.showWarning(t('friends.cantAddSelf'))
        return
      }
      await friends.sendRequest(player.id, found.id)
      toast.showInfo(t('friends.requestSent', { username: found.username }))
      setAddUsername('')
      invalidate()
    } catch (err) {
      const appErr = catchToAppError(err)
      if (appErr.reason === 'NOT_FOUND') {
        toast.showWarning(t('friends.playerNotFound', { username }))
      } else {
        toast.showError(appErr)
      }
    } finally {
      setAddPending(false)
    }
  }

  return (
    <Popover
      open={true}
      onClose={onClose}
      anchor={anchor}
      id={id}
      placement={placement}
      unstyled={true}
      className={styles.panel}
      testId='friends-panel'
      aria-labelledby='friends-title'
    >
      <div className={styles.header}>
        <h2 ref={titleRef} className={styles.title} id='friends-title' tabIndex={-1}>
          {t('friends.title')}
        </h2>
        <button
          type='button'
          className={styles.closeBtn}
          onClick={() => {
            focusAnchor(anchor)
            onClose()
          }}
          aria-label={t('common.closeDialog')}
        >
          <Icon name='close' />
        </button>
      </div>

      <form className={styles.addFriendRow} onSubmit={handleAddFriend}>
        <input
          className={styles.addFriendInput}
          {...testId('add-friend-input')}
          aria-label={t('friends.addFriend')}
          value={addUsername}
          onChange={e => setAddUsername(e.target.value)}
          placeholder={t('friends.addPlaceholder')}
          disabled={addPending}
        />
        <button
          className='btn btn-primary btn-sm'
          {...testId('add-friend-btn')}
          type='submit'
          disabled={addPending || !addUsername.trim()}
        >
          {addPending ? '...' : t('friends.add')}
        </button>
      </form>

      <div className={styles.tabs}>
        <button
          type='button'
          {...testId('friends-tab')}
          className={`${styles.tab} ${tab === 'friends' ? styles.tabActive : ''}`}
          aria-pressed={tab === 'friends'}
          onClick={() => setTab('friends')}
        >
          {t('friends.friendsCount', { count: safeFriends.length })}
        </button>
        <button
          type='button'
          {...testId('pending-tab')}
          className={`${styles.tab} ${tab === 'pending' ? styles.tabActive : ''}`}
          aria-pressed={tab === 'pending'}
          onClick={() => setTab('pending')}
        >
          {t('friends.pending')}
          {pendingCount > 0 && <span className={styles.tabBadge}>{pendingCount}</span>}
        </button>
      </div>

      <div className={styles.list}>
        {tab === 'friends' &&
          (safeFriends.length === 0 ? (
            <p className={styles.empty}>{t('friends.noFriends')}</p>
          ) : (
            safeFriends.map(f => (
              <FriendItem
                key={f.friend_id}
                friendId={f.friend_id}
                username={f.friend_username}
                avatar={f.friend_avatar}
                online={onlineMap[f.friend_id] ?? false}
                playing={playingMap.get(f.friend_id)}
                onDM={onOpenDM}
                onRemove={id => {
                  setPendingId(id)
                  removeMut.mutate(id)
                }}
                onBlock={(id, username, avatar) => block({ targetId: id, username, avatar })}
                onOpenProfile={onClose}
                onWatch={onClose}
                removePending={pendingId === f.friend_id}
                blockPending={blockPending}
              />
            ))
          ))}

        {tab === 'pending' &&
          (safePending.length === 0 ? (
            <p className={styles.empty}>{t('friends.noPending')}</p>
          ) : (
            safePending.map(f => (
              <PendingRequestItem
                key={f.friend_id}
                requesterId={f.friend_id}
                username={f.friend_username}
                avatar={f.friend_avatar}
                onAccept={id => {
                  setPendingId(id)
                  acceptMut.mutate(id)
                }}
                onDecline={id => {
                  setPendingId(id)
                  declineMut.mutate(id)
                }}
                pending={pendingId === f.friend_id}
              />
            ))
          ))}
      </div>
    </Popover>
  )
}

// Floating button rendered globally
interface FriendsButtonProps {
  pendingCount: number
  onClick: () => void
  /** Whether the friends panel is open (`aria-expanded`). */
  expanded?: boolean
  /** Id of the panel it opens (`aria-controls`). */
  controls?: string
  ref?: Ref<HTMLButtonElement>
}

export function FriendsButton({
  pendingCount,
  onClick,
  expanded = false,
  controls,
  ref,
}: FriendsButtonProps) {
  const { t } = useTranslation()
  return (
    <button
      ref={ref}
      type='button'
      id={FRIENDS_ANCHOR_ID}
      className={styles.floatingBtn}
      onClick={onClick}
      aria-haspopup='dialog'
      aria-expanded={expanded}
      aria-controls={expanded ? controls : undefined}
      {...testId('friends-btn')}
    >
      <Icon name='users' size='sm' />
      {t('friends.title')}
      {pendingCount > 0 && <span className={styles.floatingBadge}>{pendingCount}</span>}
    </button>
  )
}
