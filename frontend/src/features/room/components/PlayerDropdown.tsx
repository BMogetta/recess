import { type KeyboardEvent, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { RoomPlayer } from '@/lib/schema-generated.zod'
import styles from '../Room.module.css'

interface PlayerDropdownProps {
  target: RoomPlayer
  isMuted: boolean
  onMute: () => void
  onUnmute: () => void
  onBlock: () => void
  onUnblock: () => void
  onAddFriend: () => void
  onSendDM: () => void
  /** Escape closes the menu and hands focus back to the name that opened it. */
  onClose?: () => void
}

export function PlayerDropdown({
  isMuted,
  onMute,
  onUnmute,
  onBlock,
  onUnblock,
  onAddFriend,
  onSendDM,
  onClose,
}: PlayerDropdownProps) {
  const { t } = useTranslation()
  const menuRef = useRef<HTMLDivElement>(null)
  const [placement, setPlacement] = useState<'bottom' | 'top'>('bottom')

  // Open upward when the menu would run past the bottom of the viewport.
  useLayoutEffect(() => {
    const menu = menuRef.current
    if (!menu) return
    const rect = menu.getBoundingClientRect()
    if (rect.bottom > window.innerHeight && rect.top - rect.height > 0) setPlacement('top')
  }, [])

  useEffect(() => {
    menuRef.current?.querySelector<HTMLButtonElement>('[role="menuitem"]')?.focus()
  }, [])

  function items(): HTMLButtonElement[] {
    return Array.from(
      menuRef.current?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]') ?? [],
    )
  }

  function handleKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (e.key === 'Escape') {
      // Handled here, so the room panel does not also close.
      e.preventDefault()
      e.stopPropagation()
      const trigger =
        menuRef.current?.parentElement?.querySelector<HTMLElement>('[aria-haspopup="menu"]')
      onClose?.()
      trigger?.focus()
      return
    }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const list = items()
    const index = list.indexOf(document.activeElement as HTMLButtonElement)
    const step = e.key === 'ArrowDown' ? 1 : -1
    list[(index + step + list.length) % list.length]?.focus()
  }

  return (
    <div
      ref={menuRef}
      className={styles.dropdown}
      data-placement={placement}
      role='menu'
      tabIndex={-1}
      onKeyDown={handleKeyDown}
    >
      {isMuted ? (
        <button type='button' role='menuitem' className={styles.dropdownItem} onClick={onUnmute}>
          {t('room.unmuteSession')}
        </button>
      ) : (
        <button type='button' role='menuitem' className={styles.dropdownItem} onClick={onMute}>
          {t('room.muteSession')}
        </button>
      )}
      <button type='button' role='menuitem' className={styles.dropdownItem} onClick={onBlock}>
        {t('profile.block')}
      </button>
      <button type='button' role='menuitem' className={styles.dropdownItem} onClick={onUnblock}>
        {t('profile.unblock')}
      </button>
      <hr className={styles.dropdownDivider} />
      <button type='button' role='menuitem' className={styles.dropdownItem} onClick={onAddFriend}>
        {t('room.addFriend')}
      </button>
      <button type='button' role='menuitem' className={styles.dropdownItem} onClick={onSendDM}>
        {t('room.sendDm')}
      </button>
    </div>
  )
}
