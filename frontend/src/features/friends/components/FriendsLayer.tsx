import { useEffect } from 'react'
import { usePendingFriendCount } from '@/features/friends/hooks/usePendingFriendCount'
import { FriendsEntry } from '@/lib/preferences'
import { useSettingsStore } from '@/stores/settingsStore'
import { useAppStore } from '@/stores/store'
import { FRIENDS_PANEL_ID, FriendsButton, FriendsPanel } from './FriendsPanel'

/**
 * The floating friends button and the friends panel. The friends_entry
 * setting picks the entry: with "header", AppHeader renders the entry and
 * this renders only the panel, opened downward from it. Both entries toggle
 * the same `friendsOpen` state, so the panel behaves the same either way.
 */
export function FriendsLayer() {
  const player = useAppStore(s => s.player)!
  const friendsOpen = useAppStore(s => s.friendsOpen)
  const setFriendsOpen = useAppStore(s => s.setFriendsOpen)
  const setDmTarget = useAppStore(s => s.setDmTarget)
  const inHeader = useSettingsStore(s => s.settings.friends_entry) === FriendsEntry.Header

  // Moving the entry unmounts the panel's anchor: close the panel with it.
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs on entry switches only
  useEffect(() => {
    useAppStore.getState().setFriendsOpen(false)
  }, [inHeader])

  const pendingCount = usePendingFriendCount(player.id, !inHeader)

  return (
    <>
      {!inHeader && (
        <FriendsButton
          pendingCount={pendingCount}
          onClick={() => setFriendsOpen(!friendsOpen)}
          expanded={friendsOpen}
          controls={FRIENDS_PANEL_ID}
        />
      )}

      {friendsOpen && (
        <FriendsPanel
          id={FRIENDS_PANEL_ID}
          placement={inHeader ? 'bottom-end' : 'top-start'}
          onClose={() => setFriendsOpen(false)}
          onOpenDM={id => {
            setFriendsOpen(false)
            setDmTarget(id)
          }}
        />
      )}
    </>
  )
}
