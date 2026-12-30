import { type ReactNode, useEffect, useId, useRef } from 'react'
import { testId } from '@/utils/testId'
import styles from '../Room.module.css'

type PopoverId = 'settings' | 'bot' | 'invite' | 'chat'

/** 'room' tools are for everyone; 'host' tools only change things for the host. */
export type ToolbarGroup = 'room' | 'host'

interface ToolbarItem {
  id: PopoverId
  label: string
  icon: ReactNode
  badge?: number
  visible: boolean
  disabled?: boolean
  /** Why the item is disabled, shown as its tooltip and read with its name. */
  disabledReason?: string
  group?: ToolbarGroup
}

interface Props {
  items: ToolbarItem[]
  activePopover: PopoverId | null
  onToggle: (id: PopoverId) => void
  /** Group headings, e.g. { room: 'Room', host: 'Host controls' }. */
  groupLabels?: Partial<Record<ToolbarGroup, string>>
  children?: ReactNode
}

export function RoomToolbar({ items, activePopover, onToggle, groupLabels, children }: Props) {
  const visibleItems = items.filter(i => i.visible)
  const groups = (['room', 'host'] as const)
    .map(group => ({ group, items: visibleItems.filter(i => (i.group ?? 'room') === group) }))
    .filter(g => g.items.length > 0)
  const popoverId = useId()
  const toolbarRef = useRef<HTMLDivElement>(null)

  // Escape closes the open panel wherever focus is, and focus goes back to
  // the tool button that opened it.
  useEffect(() => {
    if (!activePopover) return
    const onKey = (e: KeyboardEvent) => {
      // Inner handlers (menus, IME composition) get the key first.
      if (e.key !== 'Escape' || e.defaultPrevented || e.isComposing) return
      onToggle(activePopover)
      toolbarRef.current
        ?.querySelector<HTMLButtonElement>(`[aria-controls="${CSS.escape(popoverId)}"]`)
        ?.focus()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [activePopover, onToggle, popoverId])

  return (
    <div className={styles.popoverWrap}>
      <div className={styles.toolbar} ref={toolbarRef}>
        {groups.map(({ group, items: groupItems }) => (
          // biome-ignore lint/a11y/useSemanticElements: fieldset adds form chrome to a toolbar group
          <div
            key={group}
            className={styles.toolbarGroup}
            data-group={group}
            role='group'
            aria-label={groupLabels?.[group]}
          >
            {groupLabels?.[group] && (
              <span className={styles.toolbarGroupLabel} aria-hidden='true'>
                {groupLabels[group]}
              </span>
            )}
            <div className={styles.toolbarButtons}>
              {groupItems.map(item => (
                <button
                  type='button'
                  key={item.id}
                  className={`${styles.toolbarBtn} ${activePopover === item.id ? styles.toolbarBtnActive : ''}`}
                  onClick={() => {
                    if (!item.disabled) onToggle(item.id)
                  }}
                  title={item.disabled && item.disabledReason ? item.disabledReason : item.label}
                  aria-label={
                    item.disabled && item.disabledReason
                      ? `${item.label}. ${item.disabledReason}`
                      : item.label
                  }
                  aria-expanded={activePopover === item.id}
                  aria-controls={activePopover === item.id ? popoverId : undefined}
                  // aria-disabled keeps the button focusable, so keyboard
                  // users still reach it and hear why it is unavailable.
                  aria-disabled={item.disabled || undefined}
                  {...testId(`toolbar-${item.id}`)}
                >
                  {item.icon}
                  <span className={styles.toolbarBtnText} aria-hidden='true'>
                    {item.label}
                  </span>
                  {item.badge != null && item.badge > 0 && (
                    <span className={styles.toolbarBadge}>
                      {item.badge > 9 ? '9+' : item.badge}
                    </span>
                  )}
                </button>
              ))}
            </div>
          </div>
        ))}
      </div>

      {activePopover && (
        <>
          <button
            type='button'
            className={styles.popoverBackdrop}
            tabIndex={-1}
            aria-label='Close popover'
            onClick={() => onToggle(activePopover)}
          />
          <div
            id={popoverId}
            className={styles.popover}
            role='dialog'
            aria-label={visibleItems.find(i => i.id === activePopover)?.label}
          >
            {children}
          </div>
        </>
      )}
    </div>
  )
}

// --- Icon SVGs ---------------------------------------------------------------

export const SettingsIcon = (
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
)

export const BotIcon = (
  <svg
    aria-hidden='true'
    width='16'
    height='16'
    viewBox='0 0 24 24'
    fill='none'
    stroke='currentColor'
    strokeWidth='1.5'
  >
    <rect x='3' y='8' width='18' height='12' rx='2' />
    <circle cx='9' cy='14' r='1.5' />
    <circle cx='15' cy='14' r='1.5' />
    <path d='M12 2v4' />
    <path d='M8 6h8' />
  </svg>
)

export const InviteIcon = (
  <svg
    aria-hidden='true'
    width='16'
    height='16'
    viewBox='0 0 24 24'
    fill='none'
    stroke='currentColor'
    strokeWidth='1.5'
  >
    <rect x='8' y='2' width='8' height='4' rx='1' />
    <path d='M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2' />
  </svg>
)

export const ChatIcon = (
  <svg
    aria-hidden='true'
    width='16'
    height='16'
    viewBox='0 0 24 24'
    fill='none'
    stroke='currentColor'
    strokeWidth='1.5'
  >
    <path d='M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z' />
  </svg>
)
