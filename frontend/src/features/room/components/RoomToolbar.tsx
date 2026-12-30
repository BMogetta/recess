import type { MouseEvent, ReactNode } from 'react'
import { testId } from '@/utils/testId'
import styles from '../Room.module.css'

export type PanelId = 'settings' | 'bot' | 'invite' | 'chat'

interface ToolbarItem {
  id: PanelId
  label: string
  icon: ReactNode
  badge?: number
  visible: boolean
  disabled?: boolean
  /** Why the item is disabled, shown as its tooltip and read with its name. */
  disabledReason?: string
  /** Host-only tools get the accent treatment so the host can find them. */
  hostOnly?: boolean
}

interface Props {
  items: ToolbarItem[]
  activePopover: PanelId | null
  /** Called with the clicked button, so focus can return to it on close. */
  onToggle: (id: PanelId, trigger: HTMLElement) => void
  /** DOM id of the open panel, for aria-controls. */
  panelId?: string
  label?: string
}

/** One row of room tools. The panels they open render elsewhere, in an overlay. */
export function RoomToolbar({ items, activePopover, onToggle, panelId, label }: Props) {
  const visibleItems = items.filter(i => i.visible)

  return (
    // biome-ignore lint/a11y/useSemanticElements: fieldset adds form chrome to a toolbar group
    <div className={styles.toolbar} role='group' aria-label={label} {...testId('room-toolbar')}>
      {visibleItems.map(item => {
        const active = activePopover === item.id
        return (
          <button
            type='button'
            key={item.id}
            className={`${styles.toolbarBtn} ${active ? styles.toolbarBtnActive : ''}`}
            data-host-only={item.hostOnly || undefined}
            data-panel={item.id}
            onClick={(e: MouseEvent<HTMLButtonElement>) => {
              if (!item.disabled) onToggle(item.id, e.currentTarget)
            }}
            title={item.disabled && item.disabledReason ? item.disabledReason : item.label}
            aria-label={
              item.disabled && item.disabledReason
                ? `${item.label}. ${item.disabledReason}`
                : item.label
            }
            aria-expanded={active}
            aria-controls={active ? panelId : undefined}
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
              <span className={styles.toolbarBadge}>{item.badge > 9 ? '9+' : item.badge}</span>
            )}
          </button>
        )
      })}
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
