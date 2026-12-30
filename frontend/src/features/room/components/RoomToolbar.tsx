import type { MouseEvent, ReactNode } from 'react'
import { Icon } from '@/ui/icons'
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

// --- Toolbar icons -------------------------------------------------------------

export const SettingsIcon = <Icon name='settings' />

export const BotIcon = <Icon name='bot' />

export const InviteIcon = <Icon name='clipboard' />

export const ChatIcon = <Icon name='message' />
