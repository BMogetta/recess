import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { ConfirmDialog } from '@/ui/confirm'
import { RoomPanel } from '../RoomPanel'

function AskButton() {
  const [ask, setAsk] = useState(false)
  return (
    <>
      <button type='button' onClick={() => setAsk(true)}>
        Ask
      </button>
      {ask && (
        <ConfirmDialog
          title='Sure?'
          message='This cannot be undone.'
          confirmLabel='Yes'
          onConfirm={() => setAsk(false)}
          onCancel={() => setAsk(false)}
        />
      )}
    </>
  )
}

function renderPanel(onClose = vi.fn()) {
  render(
    <RoomPanel id='panel' title='Add Bot' onClose={onClose}>
      <button type='button'>First control</button>
    </RoomPanel>,
  )
  return onClose
}

describe('RoomPanel', () => {
  it('renders a dialog named by its title with the content', () => {
    renderPanel()
    expect(screen.getByRole('dialog', { name: 'Add Bot' })).toHaveAttribute('id', 'panel')
    expect(screen.getByText('First control')).toBeInTheDocument()
  })

  it('moves focus to the first control in the content', () => {
    renderPanel()
    expect(screen.getByText('First control')).toHaveFocus()
  })

  it('closes on Escape and asks to return focus', () => {
    const onClose = renderPanel()
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(onClose).toHaveBeenCalledWith(true)
  })

  it('ignores an Escape an inner handler already took', () => {
    const onClose = renderPanel()
    const event = new KeyboardEvent('keydown', { key: 'Escape', cancelable: true })
    event.preventDefault()
    document.dispatchEvent(event)
    expect(onClose).not.toHaveBeenCalled()
  })

  it('closes from the close button and from a click outside', () => {
    const onClose = renderPanel()
    fireEvent.click(screen.getByTestId('room-panel-close'))
    expect(onClose).toHaveBeenLastCalledWith(true)
    fireEvent.click(document.querySelector('[class*="popoverBackdrop"]')!)
    expect(onClose).toHaveBeenLastCalledWith(false)
  })

  it('is non-modal by default and traps Tab when modal', () => {
    const { unmount } = render(
      <RoomPanel id='a' title='Wide' onClose={vi.fn()}>
        <button type='button'>Only</button>
      </RoomPanel>,
    )
    expect(screen.getByRole('dialog')).not.toHaveAttribute('aria-modal')
    unmount()

    render(
      <RoomPanel id='b' title='Sheet' onClose={vi.fn()} modal={true}>
        <button type='button'>Inner</button>
      </RoomPanel>,
    )
    const dialog = screen.getByRole('dialog')
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    // Close button comes first, the content control last; Tab wraps around.
    const last = screen.getByText('Inner')
    last.focus()
    fireEvent.keyDown(document, { key: 'Tab' })
    expect(screen.getByTestId('room-panel-close')).toHaveFocus()
    fireEvent.keyDown(document, { key: 'Tab', shiftKey: true })
    expect(last).toHaveFocus()
  })

  it('closes a confirmation over a room panel before the panel', async () => {
    const onPanelClose = vi.fn()
    render(
      <RoomPanel id='panel' title='Settings' onClose={onPanelClose}>
        <AskButton />
      </RoomPanel>,
    )
    await userEvent.click(screen.getByRole('button', { name: 'Ask' }))
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(onPanelClose).not.toHaveBeenCalled()

    await userEvent.keyboard('{Escape}')
    expect(onPanelClose).toHaveBeenCalledWith(true)
  })
})
