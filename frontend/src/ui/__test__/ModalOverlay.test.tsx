import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { ModalOverlay } from '../ModalOverlay'
import { Popover, usePopover } from '../popover'

async function nextFrame() {
  await act(async () => {
    await new Promise(r => requestAnimationFrame(() => r(null)))
  })
}

function Page({ children }: { children?: React.ReactNode }) {
  const [open, setOpen] = useState(false)
  return (
    <div>
      <button type='button'>Before</button>
      <button type='button' onClick={() => setOpen(true)}>
        Open
      </button>
      <button type='button'>After</button>
      {open && (
        <ModalOverlay onClose={() => setOpen(false)}>
          <div role='dialog' aria-modal='true' aria-labelledby='dlg-title'>
            <h2 id='dlg-title'>Dialog</h2>
            <button type='button'>First</button>
            <input aria-label='Middle' />
            {children}
            <button type='button' onClick={() => setOpen(false)}>
              Last
            </button>
          </div>
        </ModalOverlay>
      )}
    </div>
  )
}

function DialogWithPopover() {
  const pop = usePopover()
  return (
    <>
      <button type='button' {...pop.triggerProps}>
        Pick
      </button>
      <Popover {...pop.popoverProps} aria-label='Picker'>
        <button type='button'>One</button>
        <button type='button'>Two</button>
      </Popover>
    </>
  )
}

function StackedDialogs() {
  const [inner, setInner] = useState(false)
  return (
    <ModalOverlay onClose={() => {}}>
      <div role='dialog' aria-modal='true' aria-label='Outer'>
        <button type='button' onClick={() => setInner(true)}>
          Open inner
        </button>
        <button type='button'>Outer last</button>
        {inner && (
          <ModalOverlay onClose={() => setInner(false)}>
            <div role='dialog' aria-modal='true' aria-label='Inner'>
              <button type='button'>Inner first</button>
              <button type='button' onClick={() => setInner(false)}>
                Inner close
              </button>
            </div>
          </ModalOverlay>
        )}
      </div>
    </ModalOverlay>
  )
}

describe('ModalOverlay focus trap', () => {
  it('moves focus to the first focusable element on open', async () => {
    render(<Page />)
    await userEvent.click(screen.getByRole('button', { name: 'Open' }))
    expect(screen.getByRole('button', { name: 'First' })).toHaveFocus()
  })

  it('focuses the labelled heading when the dialog has nothing focusable', () => {
    render(
      <ModalOverlay onClose={vi.fn()}>
        <div role='dialog' aria-modal='true' aria-labelledby='empty-title'>
          <h2 id='empty-title'>Nothing here</h2>
        </div>
      </ModalOverlay>,
    )
    const heading = screen.getByRole('heading', { name: 'Nothing here' })
    expect(heading).toHaveFocus()
    expect(heading).toHaveAttribute('tabindex', '-1')
  })

  it('keeps focus a child already placed with autoFocus', () => {
    render(
      <ModalOverlay onClose={vi.fn()}>
        <div role='dialog' aria-modal='true' aria-label='Auto'>
          <button type='button'>Close</button>
          {/* biome-ignore lint/a11y/noAutofocus: the behaviour under test */}
          <input aria-label='Name' autoFocus={true} />
        </div>
      </ModalOverlay>,
    )
    expect(screen.getByRole('textbox', { name: 'Name' })).toHaveFocus()
  })

  it('wraps Tab from the last element to the first', async () => {
    render(<Page />)
    await userEvent.click(screen.getByRole('button', { name: 'Open' }))
    await userEvent.tab()
    expect(screen.getByRole('textbox', { name: 'Middle' })).toHaveFocus()
    await userEvent.tab()
    expect(screen.getByRole('button', { name: 'Last' })).toHaveFocus()
    await userEvent.tab()
    expect(screen.getByRole('button', { name: 'First' })).toHaveFocus()
  })

  it('wraps Shift+Tab from the first element to the last', async () => {
    render(<Page />)
    await userEvent.click(screen.getByRole('button', { name: 'Open' }))
    await userEvent.tab({ shift: true })
    expect(screen.getByRole('button', { name: 'Last' })).toHaveFocus()
    await userEvent.tab({ shift: true })
    expect(screen.getByRole('textbox', { name: 'Middle' })).toHaveFocus()
  })

  it('pulls focus back when something outside the dialog takes it', async () => {
    render(<Page />)
    await userEvent.click(screen.getByRole('button', { name: 'Open' }))
    await userEvent.tab()
    act(() => screen.getByRole('button', { name: 'After', hidden: true }).focus())
    expect(screen.getByRole('textbox', { name: 'Middle' })).toHaveFocus()
  })

  it('returns focus to the opener on close', async () => {
    render(<Page />)
    const opener = screen.getByRole('button', { name: 'Open' })
    await userEvent.click(opener)
    await userEvent.click(screen.getByRole('button', { name: 'Last' }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(opener).toHaveFocus()
  })

  it('returns focus to the opener after Escape', async () => {
    render(<Page />)
    const opener = screen.getByRole('button', { name: 'Open' })
    await userEvent.click(opener)
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(opener).toHaveFocus()
  })

  it('leaves focus inside a popover opened from the dialog', async () => {
    render(
      <Page>
        <DialogWithPopover />
      </Page>,
    )
    await userEvent.click(screen.getByRole('button', { name: 'Open' }))
    await userEvent.click(screen.getByRole('button', { name: 'Pick' }))
    await nextFrame()
    const one = screen.getByRole('button', { name: 'One' })
    expect(one).toHaveFocus()

    await userEvent.tab()
    expect(screen.getByRole('button', { name: 'Two' })).toHaveFocus()

    // Tab past the popover's last control closes it and continues from the
    // trigger, still inside the dialog.
    await userEvent.tab()
    expect(screen.queryByRole('dialog', { name: 'Picker' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Last' })).toHaveFocus()
  })

  it('closes only the popover on Escape and keeps focus in the dialog', async () => {
    render(
      <Page>
        <DialogWithPopover />
      </Page>,
    )
    await userEvent.click(screen.getByRole('button', { name: 'Open' }))
    const trigger = screen.getByRole('button', { name: 'Pick' })
    await userEvent.click(trigger)
    await nextFrame()
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('dialog', { name: 'Picker' })).not.toBeInTheDocument()
    expect(screen.getByRole('dialog', { name: 'Dialog' })).toBeInTheDocument()
    expect(trigger).toHaveFocus()
  })

  it('lands on the trigger on Shift+Tab out of a popover', async () => {
    render(
      <Page>
        <DialogWithPopover />
      </Page>,
    )
    await userEvent.click(screen.getByRole('button', { name: 'Open' }))
    const trigger = screen.getByRole('button', { name: 'Pick' })
    await userEvent.click(trigger)
    await nextFrame()
    await userEvent.tab({ shift: true })
    expect(screen.queryByRole('dialog', { name: 'Picker' })).not.toBeInTheDocument()
    expect(trigger).toHaveFocus()
  })

  it('counts one stop per radio group when wrapping', async () => {
    render(
      <ModalOverlay onClose={vi.fn()}>
        <div role='dialog' aria-modal='true' aria-label='Colours'>
          <button type='button'>Close</button>
          <input type='radio' name='colour' aria-label='Red' defaultChecked={true} />
          <input type='radio' name='colour' aria-label='Blue' />
        </div>
      </ModalOverlay>,
    )
    await userEvent.tab()
    expect(screen.getByRole('radio', { name: 'Red' })).toHaveFocus()
    // Blue is not a Tab stop, so Red is the last one and Tab wraps.
    await userEvent.tab()
    expect(screen.getByRole('button', { name: 'Close' })).toHaveFocus()
  })

  it('traps focus in the topmost of stacked dialogs and hands it back on close', async () => {
    render(<StackedDialogs />)
    const openInner = screen.getByRole('button', { name: 'Open inner' })
    expect(openInner).toHaveFocus()

    await userEvent.click(openInner)
    expect(screen.getByRole('button', { name: 'Inner first' })).toHaveFocus()
    await userEvent.tab()
    expect(screen.getByRole('button', { name: 'Inner close' })).toHaveFocus()
    await userEvent.tab()
    expect(screen.getByRole('button', { name: 'Inner first' })).toHaveFocus()

    await userEvent.click(screen.getByRole('button', { name: 'Inner close' }))
    expect(openInner).toHaveFocus()
    await userEvent.tab()
    expect(screen.getByRole('button', { name: 'Outer last' })).toHaveFocus()
    await userEvent.tab()
    expect(openInner).toHaveFocus()
  })
})
