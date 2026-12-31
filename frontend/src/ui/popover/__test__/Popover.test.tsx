import { act, fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { ModalOverlay } from '@/ui/ModalOverlay'
import { Popover, usePopover } from '../Popover'

async function nextFrame() {
  await act(async () => {
    await new Promise(r => requestAnimationFrame(() => r(null)))
  })
}

function Harness({ onClose }: { onClose?: (reason: string) => void }) {
  const pop = usePopover()
  return (
    <div>
      <button type='button' {...pop.triggerProps}>
        Filters
      </button>
      <p>Content below</p>
      <button type='button'>Elsewhere</button>
      <Popover
        {...pop.popoverProps}
        onClose={reason => {
          onClose?.(reason)
          pop.close()
        }}
        aria-label='Filters'
      >
        <input aria-label='Search' />
        <button type='button'>Apply</button>
      </Popover>
    </div>
  )
}

function Nested() {
  const pop = usePopover()
  const [confirm, setConfirm] = useState(false)
  return (
    <>
      <button type='button' {...pop.triggerProps}>
        Open
      </button>
      <Popover {...pop.popoverProps} aria-label='Panel'>
        <button type='button' onClick={() => setConfirm(true)}>
          Ask
        </button>
        {confirm && (
          <ModalOverlay onClose={() => setConfirm(false)}>
            <div role='alertdialog' aria-label='Confirm'>
              <button type='button'>Yes</button>
            </div>
          </ModalOverlay>
        )}
      </Popover>
    </>
  )
}

function InModal({ onModalClose }: { onModalClose: () => void }) {
  const pop = usePopover()
  return (
    <ModalOverlay onClose={onModalClose}>
      <div role='dialog' aria-modal='true' aria-label='Modal'>
        <button type='button' {...pop.triggerProps}>
          Pick
        </button>
        <Popover {...pop.popoverProps} aria-label='Picker'>
          <button type='button'>One</button>
        </Popover>
      </div>
    </ModalOverlay>
  )
}

function Roving() {
  const pop = usePopover({ kind: 'listbox' })
  return (
    <>
      <button type='button' {...pop.triggerProps}>
        Game
      </button>
      <button type='button'>Next</button>
      <Popover {...pop.popoverProps} aria-label='Games'>
        <input aria-label='Filter' />
        <div role='listbox' aria-label='Options'>
          <div role='option' aria-selected={true} tabIndex={0}>
            One
          </div>
          <div role='option' aria-selected={false} tabIndex={-1}>
            Two
          </div>
        </div>
      </Popover>
    </>
  )
}

describe('Popover', () => {
  it('wires aria-expanded and aria-controls on the trigger', async () => {
    render(<Harness />)
    const trigger = screen.getByRole('button', { name: 'Filters' })
    expect(trigger).toHaveAttribute('aria-expanded', 'false')
    expect(trigger).toHaveAttribute('aria-haspopup', 'dialog')
    expect(trigger).not.toHaveAttribute('aria-controls')

    await userEvent.click(trigger)
    const dialog = screen.getByRole('dialog', { name: 'Filters' })
    expect(trigger).toHaveAttribute('aria-expanded', 'true')
    expect(trigger).toHaveAttribute('aria-controls', dialog.id)
    expect(dialog).toHaveAttribute('aria-modal', 'false')
  })

  it('renders in a portal outside the page flow', async () => {
    const { container } = render(<Harness />)
    await userEvent.click(screen.getByRole('button', { name: 'Filters' }))
    const dialog = screen.getByRole('dialog')
    expect(container.contains(dialog)).toBe(false)
    expect(dialog.parentElement).toBe(document.body)
  })

  it('moves focus to the first focusable element on open', async () => {
    render(<Harness />)
    await userEvent.click(screen.getByRole('button', { name: 'Filters' }))
    await nextFrame()
    expect(screen.getByRole('textbox', { name: 'Search' })).toHaveFocus()
  })

  it('closes on Escape and returns focus to the trigger', async () => {
    const onClose = vi.fn()
    render(<Harness onClose={onClose} />)
    const trigger = screen.getByRole('button', { name: 'Filters' })
    await userEvent.click(trigger)
    await nextFrame()
    await userEvent.keyboard('{Escape}')
    expect(onClose).toHaveBeenCalledWith('escape')
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(trigger).toHaveFocus()
  })

  it('closes on a click outside, but not on a click inside', async () => {
    const onClose = vi.fn()
    render(<Harness onClose={onClose} />)
    await userEvent.click(screen.getByRole('button', { name: 'Filters' }))
    await userEvent.click(screen.getByRole('button', { name: 'Apply' }))
    expect(screen.getByRole('dialog')).toBeInTheDocument()
    await userEvent.click(screen.getByText('Content below'))
    expect(onClose).toHaveBeenCalledWith('outside')
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('toggles closed from its trigger instead of reopening', async () => {
    render(<Harness />)
    const trigger = screen.getByRole('button', { name: 'Filters' })
    await userEvent.click(trigger)
    await userEvent.click(trigger)
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(trigger).toHaveAttribute('aria-expanded', 'false')
  })

  it('closes when focus moves outside the panel', async () => {
    const onClose = vi.fn()
    render(<Harness onClose={onClose} />)
    await userEvent.click(screen.getByRole('button', { name: 'Filters' }))
    await nextFrame()
    act(() => screen.getByRole('button', { name: 'Elsewhere' }).focus())
    await act(async () => {
      await new Promise(r => setTimeout(r, 5))
    })
    expect(onClose).toHaveBeenCalledWith('focusout')
  })

  it('treats nested portals rendered by its children as inside', async () => {
    render(<Nested />)
    await userEvent.click(screen.getByRole('button', { name: 'Open' }))
    await userEvent.click(screen.getByRole('button', { name: 'Ask' }))
    await userEvent.click(screen.getByRole('button', { name: 'Yes' }))
    expect(screen.getByRole('dialog', { name: 'Panel' })).toBeInTheDocument()
  })

  it('leaves Escape inside a dialog opened from the panel to that dialog', async () => {
    render(<Nested />)
    await userEvent.click(screen.getByRole('button', { name: 'Open' }))
    await userEvent.click(screen.getByRole('button', { name: 'Ask' }))
    const yes = screen.getByRole('button', { name: 'Yes' })
    act(() => yes.focus())
    fireEvent.keyDown(yes, { key: 'Escape' })
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(screen.getByRole('dialog', { name: 'Panel' })).toBeInTheDocument()
  })

  it('closes first on Escape from its trigger inside a modal', async () => {
    const onModalClose = vi.fn()
    render(<InModal onModalClose={onModalClose} />)
    const trigger = screen.getByRole('button', { name: 'Pick' })
    await userEvent.click(trigger)
    act(() => trigger.focus())
    fireEvent.keyDown(trigger, { key: 'Escape' })
    expect(screen.queryByRole('dialog', { name: 'Picker' })).toBeNull()
    expect(onModalClose).not.toHaveBeenCalled()
  })

  it('handles Escape before a modal underneath it', async () => {
    const onModalClose = vi.fn()
    render(<InModal onModalClose={onModalClose} />)
    await userEvent.click(screen.getByRole('button', { name: 'Pick' }))
    fireEvent.keyDown(document.activeElement ?? document.body, { key: 'Escape' })
    expect(screen.queryByRole('dialog', { name: 'Picker' })).toBeNull()
    expect(onModalClose).not.toHaveBeenCalled()
    fireEvent.keyDown(document.body, { key: 'Escape' })
    expect(onModalClose).toHaveBeenCalledTimes(1)
  })

  it('does not change the layout of the content around its trigger', async () => {
    const { container } = render(<Harness />)
    const before = container.innerHTML
    await userEvent.click(screen.getByRole('button', { name: 'Filters' }))
    // Only trigger attributes change in place; the panel lives in body.
    expect(container.querySelectorAll('[role="dialog"]').length).toBe(0)
    const strip = (html: string) => html.replace(/\s*aria-[a-z]+="[^"]*"/g, '')
    expect(strip(container.innerHTML)).toBe(strip(before))
  })

  it('hands focus back to the trigger when Tab leaves the last control', async () => {
    const onClose = vi.fn()
    render(<Harness onClose={onClose} />)
    const trigger = screen.getByRole('button', { name: 'Filters' })
    await userEvent.click(trigger)
    await nextFrame()
    await userEvent.tab()
    expect(screen.getByRole('button', { name: 'Apply' })).toHaveFocus()
    fireEvent.keyDown(screen.getByRole('button', { name: 'Apply' }), { key: 'Tab' })
    expect(onClose).toHaveBeenCalledWith('focusout')
    expect(trigger).toHaveFocus()
  })

  it('lands on the trigger with Shift+Tab from the first control', async () => {
    const onClose = vi.fn()
    render(<Harness onClose={onClose} />)
    const trigger = screen.getByRole('button', { name: 'Filters' })
    await userEvent.click(trigger)
    await nextFrame()
    const search = screen.getByRole('textbox', { name: 'Search' })
    const notPrevented = fireEvent.keyDown(search, { key: 'Tab', shiftKey: true })
    expect(notPrevented).toBe(false)
    expect(onClose).toHaveBeenCalledWith('focusout')
    expect(trigger).toHaveFocus()
  })

  it('keeps Tab inside while there are more controls', async () => {
    const onClose = vi.fn()
    render(<Harness onClose={onClose} />)
    await userEvent.click(screen.getByRole('button', { name: 'Filters' }))
    await nextFrame()
    fireEvent.keyDown(screen.getByRole('textbox', { name: 'Search' }), { key: 'Tab' })
    expect(onClose).not.toHaveBeenCalled()
  })

  it('treats Tab from a roving option past the last stop as leaving', async () => {
    render(<Roving />)
    const trigger = screen.getByRole('button', { name: 'Game' })
    await userEvent.click(trigger)
    await nextFrame()
    act(() => screen.getByRole('option', { name: 'Two' }).focus())
    await userEvent.tab()
    expect(screen.queryByRole('dialog', { name: 'Games' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Next' })).toHaveFocus()
  })
})
