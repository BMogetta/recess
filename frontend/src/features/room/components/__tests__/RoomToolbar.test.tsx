import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { ChatIcon, RoomToolbar, SettingsIcon } from '../RoomToolbar'

const baseItems = [
  { id: 'settings' as const, label: 'Settings', icon: SettingsIcon, visible: true },
  { id: 'chat' as const, label: 'Chat', icon: ChatIcon, visible: true },
]

describe('RoomToolbar', () => {
  it('renders visible toolbar buttons', () => {
    render(<RoomToolbar items={baseItems} activePopover={null} onToggle={vi.fn()} />)
    expect(screen.getByTitle('Settings')).toBeInTheDocument()
    expect(screen.getByTitle('Chat')).toBeInTheDocument()
  })

  it('hides items with visible=false', () => {
    const items = [
      { id: 'settings' as const, label: 'Settings', icon: SettingsIcon, visible: false },
      { id: 'chat' as const, label: 'Chat', icon: ChatIcon, visible: true },
    ]
    render(<RoomToolbar items={items} activePopover={null} onToggle={vi.fn()} />)
    expect(screen.queryByTitle('Settings')).not.toBeInTheDocument()
    expect(screen.getByTitle('Chat')).toBeInTheDocument()
  })

  it('calls onToggle with item id when clicked', () => {
    const onToggle = vi.fn()
    render(<RoomToolbar items={baseItems} activePopover={null} onToggle={onToggle} />)
    fireEvent.click(screen.getByTitle('Settings'))
    expect(onToggle).toHaveBeenCalledWith('settings', screen.getByTitle('Settings'))
  })

  it('does not toggle a disabled item but keeps it focusable', () => {
    const onToggle = vi.fn()
    const items = [
      {
        id: 'bot' as const,
        label: 'Add Bot',
        icon: SettingsIcon,
        visible: true,
        disabled: true,
        disabledReason: 'The room is full',
      },
    ]
    render(<RoomToolbar items={items} activePopover={null} onToggle={onToggle} />)
    const btn = screen.getByRole('button', { name: 'Add Bot. The room is full' })
    fireEvent.click(btn)
    expect(onToggle).not.toHaveBeenCalled()
    expect(btn).toHaveAttribute('aria-disabled', 'true')
  })

  it('points the active button at the open panel', () => {
    render(
      <RoomToolbar items={baseItems} activePopover='settings' onToggle={vi.fn()} panelId='p1' />,
    )
    expect(screen.getByTitle('Settings')).toHaveAttribute('aria-controls', 'p1')
    expect(screen.getByTitle('Settings')).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByTitle('Chat')).not.toHaveAttribute('aria-controls')
  })

  it('applies active style to active popover button', () => {
    render(<RoomToolbar items={baseItems} activePopover='settings' onToggle={vi.fn()} />)
    // Active button should have the active class
    const btn = screen.getByTitle('Settings')
    expect(btn.className).toContain('Active')
  })

  it('shows badge when provided', () => {
    const items = [{ id: 'chat' as const, label: 'Chat', icon: ChatIcon, visible: true, badge: 3 }]
    render(<RoomToolbar items={items} activePopover={null} onToggle={vi.fn()} />)
    expect(screen.getByText('3')).toBeInTheDocument()
  })

  it('shows 9+ for badge over 9', () => {
    const items = [{ id: 'chat' as const, label: 'Chat', icon: ChatIcon, visible: true, badge: 15 }]
    render(<RoomToolbar items={items} activePopover={null} onToggle={vi.fn()} />)
    expect(screen.getByText('9+')).toBeInTheDocument()
  })

  it('does not show badge when 0', () => {
    const items = [{ id: 'chat' as const, label: 'Chat', icon: ChatIcon, visible: true, badge: 0 }]
    render(<RoomToolbar items={items} activePopover={null} onToggle={vi.fn()} />)
    expect(screen.queryByText('0')).not.toBeInTheDocument()
  })
})
