import { act, fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { Menu, MenuItem, MenuSeparator, menuItemClassName } from '../Menu'

async function nextFrame() {
  await act(async () => {
    await new Promise(r => requestAnimationFrame(() => r(null)))
  })
}

function Harness({ onLogout = vi.fn() }: { onLogout?: () => void }) {
  return (
    <Menu label='Account' trigger='A' testId='acct'>
      <a href='/profile' role='menuitem' tabIndex={-1} className={menuItemClassName}>
        Profile
      </a>
      <MenuItem disabled={true}>Admin</MenuItem>
      <MenuSeparator />
      <MenuItem danger={true} onClick={onLogout}>
        Log out
      </MenuItem>
    </Menu>
  )
}

describe('Menu', () => {
  it('opens a labelled menu with menu semantics', async () => {
    render(<Harness />)
    const trigger = screen.getByRole('button', { name: 'Account' })
    expect(trigger).toHaveAttribute('aria-haspopup', 'menu')
    await userEvent.click(trigger)
    const menu = screen.getByRole('menu', { name: 'Account' })
    expect(trigger).toHaveAttribute('aria-controls', menu.id)
    expect(screen.getAllByRole('menuitem')).toHaveLength(3)
    expect(screen.getByTestId('acct-panel')).toBe(menu)
  })

  it('focuses the first item and moves with arrow keys, skipping disabled items', async () => {
    render(<Harness />)
    await userEvent.click(screen.getByRole('button', { name: 'Account' }))
    await nextFrame()
    expect(screen.getByRole('menuitem', { name: 'Profile' })).toHaveFocus()
    await userEvent.keyboard('{ArrowDown}')
    expect(screen.getByRole('menuitem', { name: 'Log out' })).toHaveFocus()
    await userEvent.keyboard('{ArrowDown}')
    expect(screen.getByRole('menuitem', { name: 'Profile' })).toHaveFocus()
    await userEvent.keyboard('{End}')
    expect(screen.getByRole('menuitem', { name: 'Log out' })).toHaveFocus()
    await userEvent.keyboard('{Home}')
    expect(screen.getByRole('menuitem', { name: 'Profile' })).toHaveFocus()
  })

  it('opens on the last item with ArrowUp on the trigger', async () => {
    render(<Harness />)
    screen.getByRole('button', { name: 'Account' }).focus()
    await userEvent.keyboard('{ArrowUp}')
    await nextFrame()
    expect(screen.getByRole('menuitem', { name: 'Log out' })).toHaveFocus()
  })

  it('runs the item action, closes and returns focus to the trigger', async () => {
    const onLogout = vi.fn()
    render(<Harness onLogout={onLogout} />)
    const trigger = screen.getByRole('button', { name: 'Account' })
    await userEvent.click(trigger)
    await userEvent.click(screen.getByRole('menuitem', { name: 'Log out' }))
    expect(onLogout).toHaveBeenCalledTimes(1)
    expect(screen.queryByRole('menu')).toBeNull()
    expect(trigger).toHaveFocus()
  })

  it('ignores clicks on disabled items and stays open', async () => {
    render(<Harness />)
    await userEvent.click(screen.getByRole('button', { name: 'Account' }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Admin' }))
    expect(screen.getByRole('menu')).toBeInTheDocument()
  })

  it('closes on Tab and gives focus back to the trigger', async () => {
    render(<Harness />)
    const trigger = screen.getByRole('button', { name: 'Account' })
    await userEvent.click(trigger)
    await nextFrame()
    fireEvent.keyDown(screen.getByRole('menuitem', { name: 'Profile' }), { key: 'Tab' })
    expect(screen.queryByRole('menu')).toBeNull()
    expect(trigger).toHaveFocus()
  })
})
