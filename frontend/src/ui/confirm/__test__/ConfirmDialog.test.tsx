import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { ConfirmDialog } from '../ConfirmDialog'

function renderDialog(props: Partial<Parameters<typeof ConfirmDialog>[0]> = {}) {
  const onConfirm = vi.fn()
  const onCancel = vi.fn()
  render(
    <ConfirmDialog
      title='Remove ana?'
      message={<p>Ana will leave your friends list.</p>}
      confirmLabel='Remove'
      onConfirm={onConfirm}
      onCancel={onCancel}
      testId='remove-dialog'
      {...props}
    />,
  )
  return { onConfirm, onCancel }
}

describe('ConfirmDialog', () => {
  it('is a labelled and described alert dialog', () => {
    renderDialog()
    const dialog = screen.getByRole('alertdialog', { name: 'Remove ana?' })
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    expect(dialog).toHaveAccessibleDescription('Ana will leave your friends list.')
  })

  it('focuses Cancel first', () => {
    renderDialog()
    expect(screen.getByRole('button', { name: 'Cancel' })).toHaveFocus()
  })

  it('confirms and cancels through its buttons', async () => {
    const { onConfirm, onCancel } = renderDialog()
    await userEvent.click(screen.getByTestId('remove-dialog-confirm'))
    expect(onConfirm).toHaveBeenCalledTimes(1)
    await userEvent.click(screen.getByTestId('remove-dialog-cancel'))
    expect(onCancel).toHaveBeenCalledTimes(1)
  })

  it('cancels on Escape', async () => {
    const { onCancel, onConfirm } = renderDialog()
    await userEvent.keyboard('{Escape}')
    expect(onCancel).toHaveBeenCalledTimes(1)
    expect(onConfirm).not.toHaveBeenCalled()
  })

  it('disables both buttons and ignores Escape while pending', async () => {
    const { onCancel } = renderDialog({ pending: true, pendingLabel: 'Removing...' })
    expect(screen.getByTestId('remove-dialog-confirm')).toBeDisabled()
    expect(screen.getByTestId('remove-dialog-confirm')).toHaveTextContent('Removing...')
    expect(screen.getByTestId('remove-dialog-cancel')).toBeDisabled()
    await userEvent.keyboard('{Escape}')
    expect(onCancel).not.toHaveBeenCalled()
  })

  it('uses a destructive confirm button unless told otherwise', () => {
    renderDialog({ danger: false })
    expect(screen.getByTestId('remove-dialog-confirm')).toHaveClass('btn-primary')
  })
})
