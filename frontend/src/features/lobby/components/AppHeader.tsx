import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DM_INBOX_ANCHOR_ID } from '@/features/friends/components/DMInboxPanel'
import {
  FRIENDS_ANCHOR_ID,
  FRIENDS_PANEL_ID,
  FriendsIcon,
} from '@/features/friends/components/FriendsPanel'
import { usePendingFriendCount } from '@/features/friends/hooks/usePendingFriendCount'
import { notifications } from '@/features/notifications/api'
import { NotificationsPanel } from '@/features/notifications/components/NotificationsPanel'
import { dm } from '@/features/room/api'
import { GAME_RULES } from '@/games/registry'
import { FriendsEntry } from '@/lib/preferences'
import { keys } from '@/lib/queryClient'
import { useSettingsStore } from '@/stores/settingsStore'
import { useAppStore } from '@/stores/store'
import { Avatar } from '@/ui/avatar'
import { Menu, MenuItem, MenuSeparator, menuItemClassName, usePopover } from '@/ui/popover'
import { RulesModal } from '@/ui/RulesModal'
import { pickRulesGame, readLastRulesGame, useRulesContextGameId } from '@/ui/rulebook/rulesGame'
import { SettingsDialog } from '@/ui/Settings'
import { testId } from '@/utils/testId'
import styles from './AppHeader.module.css'

/** DOM id of the header bell (lets the dev page preview anchor the panel). */
export const NOTIFICATIONS_ANCHOR_ID = 'header-notifications-btn'

interface Props {
  onLogout: () => void
}

export function AppHeader({ onLogout }: Props) {
  const player = useAppStore(s => s.player)!
  const { t } = useTranslation()
  const [settingsOpen, setSettingsOpen] = useState(false)
  const notifPopover = usePopover()
  const dmTarget = useAppStore(s => s.dmTarget)
  const friendsOpen = useAppStore(s => s.friendsOpen)
  // The root layout renders the floating friends button instead otherwise.
  const friendsInHeader = useSettingsStore(s => s.settings.friends_entry) === FriendsEntry.Header
  const [rulesOpen, setRulesOpen] = useState(false)
  // Read when the rulebook opens: the game of the current page (game, replay
  // or room) wins over the last one viewed this session.
  const rulesContextGameId = useRulesContextGameId()

  const { data: notifData } = useQuery({
    queryKey: keys.notifications(player.id),
    queryFn: () => notifications.list(player.id),
    refetchInterval: 30_000,
  })
  const notifList = notifData?.items ?? []

  const { data: unreadDMs } = useQuery({
    queryKey: keys.dmUnread(player.id),
    queryFn: () => dm.unreadCount(player.id),
    refetchInterval: 30_000,
  })

  const pendingFriendCount = usePendingFriendCount(player.id, friendsInHeader)

  const unreadNotifs = (notifList ?? []).filter(n => !n.read_at).length
  const unreadDMCount = unreadDMs?.count ?? 0

  return (
    <>
      <header className={styles.header} data-friends-entry={friendsInHeader ? 'header' : undefined}>
        <Link to='/' className={styles.logo}>
          <span className={styles.logoIcon}>♟</span>
          <span className={styles.logoText}>RECESS</span>
        </Link>

        <div className={styles.actions}>
          {/* Rules book */}
          <button
            type='button'
            className={styles.iconBtn}
            title={t('header.gameRules')}
            onClick={() => setRulesOpen(true)}
            {...testId('rules-btn')}
          >
            <svg
              aria-hidden='true'
              width='16'
              height='16'
              viewBox='0 0 24 24'
              fill='none'
              stroke='currentColor'
              strokeWidth='1.5'
            >
              <path d='M4 19.5A2.5 2.5 0 0 1 6.5 17H20' />
              <path d='M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z' />
            </svg>
          </button>

          {/* Notifications bell */}
          <button
            type='button'
            className={styles.iconBtn}
            {...testId('notifications-btn')}
            id={NOTIFICATIONS_ANCHOR_ID}
            title={t('header.notifications')}
            {...notifPopover.triggerProps}
          >
            <svg
              aria-hidden='true'
              width='16'
              height='16'
              viewBox='0 0 24 24'
              fill='none'
              stroke='currentColor'
              strokeWidth='1.5'
            >
              <path d='M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9' />
              <path d='M13.73 21a2 2 0 0 1-3.46 0' />
            </svg>
            {/* Name from content (label + visible count), so the badge is part of the
                accessible name and axe's label-content-name-mismatch holds. */}
            <span className={styles.srOnly}>{t('header.notifications')}</span>
            {unreadNotifs > 0 && (
              <span className={styles.badge}>{unreadNotifs > 9 ? '9+' : unreadNotifs}</span>
            )}
          </button>

          {/* DMs envelope */}
          <button
            type='button'
            className={styles.iconBtn}
            {...testId('dm-envelope-btn')}
            id={DM_INBOX_ANCHOR_ID}
            title={t('header.messages')}
            aria-haspopup='dialog'
            aria-expanded={dmTarget !== null}
            onClick={() => {
              const { dmTarget: current, setDmTarget } = useAppStore.getState()
              setDmTarget(current === null ? '__inbox__' : null)
            }}
          >
            <svg
              aria-hidden='true'
              width='16'
              height='16'
              viewBox='0 0 24 24'
              fill='none'
              stroke='currentColor'
              strokeWidth='1.5'
            >
              <rect x='2' y='4' width='20' height='16' rx='2' />
              <path d='m22 7-8.97 5.7a1.94 1.94 0 0 1-2.06 0L2 7' />
            </svg>
            {/* Name from content (label + visible count), so the badge is part of the
                accessible name and axe's label-content-name-mismatch holds. */}
            <span className={styles.srOnly}>{t('header.messages')}</span>
            {unreadDMCount > 0 && (
              <span className={styles.badge}>{unreadDMCount > 9 ? '9+' : unreadDMCount}</span>
            )}
          </button>

          {/* Friends, when the friends_entry setting puts them in the header */}
          {friendsInHeader && (
            <button
              type='button'
              className={styles.iconBtn}
              {...testId('header-friends-btn')}
              id={FRIENDS_ANCHOR_ID}
              title={t('friends.title')}
              aria-haspopup='dialog'
              aria-expanded={friendsOpen}
              aria-controls={friendsOpen ? FRIENDS_PANEL_ID : undefined}
              onClick={() => {
                const { friendsOpen: open, setFriendsOpen } = useAppStore.getState()
                setFriendsOpen(!open)
              }}
            >
              <FriendsIcon size={16} />
              {/* Name from content (label + visible count), like the bell. */}
              <span className={styles.srOnly}>{t('friends.title')}</span>
              {pendingFriendCount > 0 && (
                <span className={styles.badge}>
                  {pendingFriendCount > 9 ? '9+' : pendingFriendCount}
                </span>
              )}
            </button>
          )}

          {/* Settings gear */}
          <button
            type='button'
            className={styles.iconBtn}
            title={t('header.settings')}
            onClick={() => setSettingsOpen(true)}
            {...testId('settings-btn')}
          >
            <svg
              aria-hidden='true'
              width='16'
              height='16'
              viewBox='0 0 24 24'
              fill='none'
              stroke='currentColor'
              strokeWidth='1.5'
            >
              <circle cx='12' cy='12' r='3' />
              <path d='M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z' />
            </svg>
          </button>

          <div className={styles.divider} />

          <Menu
            label={player.username}
            testId='user-menu'
            triggerClassName={styles.avatarTrigger}
            menuClassName={styles.userMenu}
            trigger={
              <Avatar
                playerId={player.id}
                size='md'
                className={styles.avatar}
                testIdSuffix='header'
              />
            }
          >
            <div className={styles.menuHeader} role='presentation'>
              <span {...testId('player-username')} className={styles.menuUsername}>
                {player.username}
              </span>
              {(player.role === 'manager' || player.role === 'owner') && (
                <span className={styles.menuRoleTag}>{player.role}</span>
              )}
            </div>
            <MenuSeparator />
            <Link
              to='/profile/$playerId'
              params={{ playerId: player.id }}
              className={menuItemClassName}
              role='menuitem'
              tabIndex={-1}
            >
              {t('header.profile')}
            </Link>
            {(player.role === 'manager' || player.role === 'owner') && (
              <Link to='/admin' className={menuItemClassName} role='menuitem' tabIndex={-1}>
                {t('header.admin')}
              </Link>
            )}
            <MenuSeparator />
            <MenuItem danger={true} onClick={onLogout}>
              {t('auth.logout')}
            </MenuItem>
          </Menu>
        </div>
      </header>

      {/* Notifications panel */}
      {notifPopover.open && (
        <NotificationsPanel
          items={notifList}
          onClose={notifPopover.close}
          anchor={notifPopover.anchorRef}
          id={notifPopover.id}
        />
      )}

      {/* Rules modal */}
      {rulesOpen && (
        <RulesModal
          initialGameId={pickRulesGame({
            available: GAME_RULES.map(e => e.id),
            contextGameId: rulesContextGameId,
            lastViewed: readLastRulesGame(),
          })}
          contextGameId={rulesContextGameId}
          onClose={() => setRulesOpen(false)}
        />
      )}

      {/* Settings modal */}
      {settingsOpen && <SettingsDialog onClose={() => setSettingsOpen(false)} />}
    </>
  )
}
