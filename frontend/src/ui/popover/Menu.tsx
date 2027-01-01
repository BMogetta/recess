import {
  type ButtonHTMLAttributes,
  type KeyboardEvent as ReactKeyboardEvent,
  type MouseEvent as ReactMouseEvent,
  type ReactNode,
  useState,
} from 'react'
import { testId as makeTestId } from '@/utils/testId'
import { Popover, usePopover } from './Popover'
import styles from './Popover.module.css'
import type { Placement } from './position'

const ITEM_SELECTOR = '[role="menuitem"]:not([aria-disabled="true"])'

function items(menu: HTMLElement): HTMLElement[] {
  return Array.from(menu.querySelectorAll<HTMLElement>(ITEM_SELECTOR))
}

export interface MenuProps {
  /** Content of the trigger button (icon, avatar, label). */
  trigger: ReactNode
  /** Accessible name of the trigger and the menu. */
  label: string
  placement?: Placement
  triggerClassName?: string
  menuClassName?: string
  /**
   * Prefix for test ids: `<testId>-trigger` on the button and
   * `<testId>-panel` on the menu.
   */
  testId?: string
  /** The menu cannot open now (`aria-disabled`: the trigger keeps focus). */
  disabled?: boolean
  /** Work started from the menu is in flight (`aria-busy`). */
  busy?: boolean
  children: ReactNode
}

/**
 * Action menu: a trigger button plus a Popover with `role="menu"`.
 *
 * Children are `MenuItem`s, `MenuSeparator`s, or any element with
 * `role="menuitem"` and `tabIndex={-1}` (for example a router Link).
 * Arrow keys, Home and End move between items; activating an item closes
 * the menu and returns focus to the trigger. Add `data-keep-open` to an
 * item that should leave the menu open.
 */
export function Menu({
  trigger,
  label,
  placement = 'bottom-end',
  triggerClassName,
  menuClassName,
  testId,
  disabled = false,
  busy = false,
  children,
}: MenuProps) {
  const pop = usePopover({ kind: 'menu' })
  // Which item to focus when the menu opens: ArrowUp on the trigger opens
  // it on the last item.
  const [focusLast, setFocusLast] = useState(false)

  function onTriggerKeyDown(e: ReactKeyboardEvent<HTMLButtonElement>) {
    if (disabled) return
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      setFocusLast(e.key === 'ArrowUp')
      pop.setOpen(true)
    }
  }

  function onMenuKeyDown(e: ReactKeyboardEvent<HTMLDivElement>) {
    const menu = e.currentTarget
    const list = items(menu)
    if (list.length === 0) return
    const i = list.indexOf(document.activeElement as HTMLElement)
    let next: HTMLElement | undefined
    switch (e.key) {
      case 'ArrowDown':
        next = list[(i + 1) % list.length]
        break
      case 'ArrowUp':
        next = list[(i - 1 + list.length) % list.length]
        break
      case 'Home':
        next = list[0]
        break
      case 'End':
        next = list[list.length - 1]
        break
      case 'Tab':
        // Menus are a single tab stop: Tab leaves and closes (focusout).
        return
      default:
        return
    }
    e.preventDefault()
    next?.focus()
  }

  function onMenuClick(e: ReactMouseEvent<HTMLDivElement>) {
    const item = (e.target as HTMLElement).closest<HTMLElement>('[role="menuitem"]')
    if (!item || item.getAttribute('aria-disabled') === 'true') return
    if (item.hasAttribute('data-keep-open')) return
    pop.anchorRef.current?.focus()
    pop.close()
  }

  return (
    <>
      <button
        type='button'
        className={triggerClassName}
        aria-label={label}
        {...pop.triggerProps}
        aria-disabled={disabled || undefined}
        aria-busy={busy || undefined}
        onClick={() => {
          if (disabled) return
          setFocusLast(false)
          pop.toggle()
        }}
        onKeyDown={onTriggerKeyDown}
        {...(testId ? makeTestId(`${testId}-trigger`) : {})}
      >
        {trigger}
      </button>
      <Popover
        {...pop.popoverProps}
        role='menu'
        aria-label={label}
        placement={placement}
        className={`${styles.menu} ${menuClassName ?? ''}`}
        initialFocus={panel => {
          const list = items(panel)
          return (focusLast ? list[list.length - 1] : list[0]) ?? null
        }}
        onKeyDown={onMenuKeyDown}
        testId={testId ? `${testId}-panel` : undefined}
      >
        {/* biome-ignore lint/a11y/useKeyWithClickEvents: keyboard activation fires click on the focused item */}
        {/* biome-ignore lint/a11y/noStaticElementInteractions: delegates item clicks to close the menu */}
        <div className={styles.menuItems} onClick={onMenuClick}>
          {children}
        </div>
      </Popover>
    </>
  )
}

export interface MenuItemProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'role'> {
  danger?: boolean
  /** Leave the menu open after this item is activated. */
  keepOpen?: boolean
  testId?: string
}

export function MenuItem({
  danger = false,
  keepOpen = false,
  disabled,
  className,
  testId,
  children,
  onClick,
  ...rest
}: MenuItemProps) {
  return (
    <button
      type='button'
      role='menuitem'
      tabIndex={-1}
      aria-disabled={disabled || undefined}
      data-keep-open={keepOpen || undefined}
      className={`${styles.menuItem} ${danger ? styles.menuItemDanger : ''} ${className ?? ''}`}
      onClick={e => {
        if (disabled) {
          e.preventDefault()
          return
        }
        onClick?.(e)
      }}
      {...(testId ? makeTestId(testId) : {})}
      {...rest}
    >
      {children}
    </button>
  )
}

export function MenuSeparator() {
  return <hr className={styles.menuSeparator} />
}

/** Class for custom menu items (e.g. a router Link with role="menuitem"). */
export const menuItemClassName = styles.menuItem
