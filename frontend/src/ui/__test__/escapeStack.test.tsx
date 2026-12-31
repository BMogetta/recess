import { act, fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { type ReactNode, useState } from 'react'
import { describe, expect, it } from 'vitest'
import { ConfirmDialog } from '../confirm'
import { ModalOverlay } from '../ModalOverlay'
import { Popover, usePopover } from '../popover'

async function nextFrame() {
  await act(async () => {
    await new Promise(r => requestAnimationFrame(() => r(null)))
  })
}

function Dialog({
  name,
  onClose,
  children,
}: {
  name: string
  onClose: () => void
  children?: ReactNode
}) {
  return (
    <ModalOverlay onClose={onClose}>
      <div role='dialog' aria-modal='true' aria-label={name}>
        {children}
        <button type='button'>{`${name} last`}</button>
      </div>
    </ModalOverlay>
  )
}

function StackedDialogs() {
  const [outer, setOuter] = useState(true)
  const [inner, setInner] = useState(false)
  if (!outer) return <p>All closed</p>
  return (
    <Dialog name='Outer' onClose={() => setOuter(false)}>
      <button type='button' onClick={() => setInner(true)}>
        Open inner
      </button>
      {inner && <Dialog name='Inner' onClose={() => setInner(false)} />}
    </Dialog>
  )
}

function PickerButton({
  defaultOpen = false,
  children,
}: {
  defaultOpen?: boolean
  children?: ReactNode
}) {
  const pop = usePopover({ defaultOpen })
  return (
    <>
      <button type='button' {...pop.triggerProps}>
        Pick
      </button>
      <Popover {...pop.popoverProps} aria-label='Picker'>
        <button type='button'>One</button>
        {children}
      </Popover>
    </>
  )
}

function AskButton({ pending = false }: { pending?: boolean }) {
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
          pending={pending}
          onConfirm={() => setAsk(false)}
          onCancel={() => setAsk(false)}
        />
      )}
    </>
  )
}

function ModalWith({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState(true)
  return open ? (
    <Dialog name='Settings' onClose={() => setOpen(false)}>
      {children}
    </Dialog>
  ) : null
}

const settings = () => screen.queryByRole('dialog', { name: 'Settings' })
const picker = () => screen.queryByRole('dialog', { name: 'Picker' })
const confirm = () => screen.queryByRole('alertdialog')

describe('Escape with stacked overlays', () => {
  it('closes only the top of two stacked dialogs and returns focus inside the one below', async () => {
    render(<StackedDialogs />)
    const openInner = screen.getByRole('button', { name: 'Open inner' })
    await userEvent.click(openInner)
    expect(screen.getByRole('dialog', { name: 'Inner' })).toBeInTheDocument()

    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('dialog', { name: 'Inner' })).toBeNull()
    expect(screen.getByRole('dialog', { name: 'Outer' })).toBeInTheDocument()
    expect(openInner).toHaveFocus()

    await userEvent.keyboard('{Escape}')
    expect(screen.getByText('All closed')).toBeInTheDocument()
  })

  it('closes a popover inside a dialog first and the dialog on the second press', async () => {
    render(
      <ModalWith>
        <PickerButton />
      </ModalWith>,
    )
    const trigger = screen.getByRole('button', { name: 'Pick' })
    await userEvent.click(trigger)
    await nextFrame()
    expect(screen.getByRole('button', { name: 'One' })).toHaveFocus()

    await userEvent.keyboard('{Escape}')
    expect(picker()).toBeNull()
    expect(settings()).toBeInTheDocument()
    expect(trigger).toHaveFocus()

    await userEvent.keyboard('{Escape}')
    expect(settings()).toBeNull()
  })

  it('closes a popover first even when it mounts in the same commit as its dialog', async () => {
    render(
      <ModalWith>
        <PickerButton defaultOpen={true} />
      </ModalWith>,
    )
    await nextFrame()
    expect(picker()).toBeInTheDocument()
    await userEvent.keyboard('{Escape}')
    expect(picker()).toBeNull()
    expect(settings()).toBeInTheDocument()
  })

  it('closes a confirmation over a dialog without closing the dialog', async () => {
    render(
      <ModalWith>
        <AskButton />
      </ModalWith>,
    )
    const ask = screen.getByRole('button', { name: 'Ask' })
    await userEvent.click(ask)
    expect(confirm()).toBeInTheDocument()

    await userEvent.keyboard('{Escape}')
    expect(confirm()).toBeNull()
    expect(settings()).toBeInTheDocument()
    expect(ask).toHaveFocus()
  })

  it('closes a confirmation opened from a popover before the popover', async () => {
    render(
      <PickerButton>
        <AskButton />
      </PickerButton>,
    )
    await userEvent.click(screen.getByRole('button', { name: 'Pick' }))
    await userEvent.click(screen.getByRole('button', { name: 'Ask' }))
    expect(confirm()).toBeInTheDocument()

    await userEvent.keyboard('{Escape}')
    expect(confirm()).toBeNull()
    expect(picker()).toBeInTheDocument()

    await userEvent.keyboard('{Escape}')
    expect(picker()).toBeNull()
  })

  it('unwinds a dialog, a popover inside it and a confirmation from the popover one per press', async () => {
    render(
      <ModalWith>
        <PickerButton>
          <AskButton />
        </PickerButton>
      </ModalWith>,
    )
    await userEvent.click(screen.getByRole('button', { name: 'Pick' }))
    await userEvent.click(screen.getByRole('button', { name: 'Ask' }))

    await userEvent.keyboard('{Escape}')
    expect(confirm()).toBeNull()
    expect(picker()).toBeInTheDocument()
    expect(settings()).toBeInTheDocument()

    await userEvent.keyboard('{Escape}')
    expect(picker()).toBeNull()
    expect(settings()).toBeInTheDocument()

    await userEvent.keyboard('{Escape}')
    expect(settings()).toBeNull()
  })

  it('keeps the dialog below open while a pending confirmation ignores Escape', async () => {
    render(
      <ModalWith>
        <AskButton pending={true} />
      </ModalWith>,
    )
    await userEvent.click(screen.getByRole('button', { name: 'Ask' }))
    fireEvent.keyDown(document.body, { key: 'Escape' })
    expect(confirm()).toBeInTheDocument()
    expect(settings()).toBeInTheDocument()
  })

  it('leaves Escape to a widget inside the dialog that handles it', async () => {
    render(
      <ModalWith>
        <input
          aria-label='Search'
          onKeyDown={e => {
            if (e.key === 'Escape') e.preventDefault()
          }}
        />
      </ModalWith>,
    )
    const input = screen.getByRole('textbox', { name: 'Search' })
    act(() => input.focus())
    await userEvent.keyboard('{Escape}')
    expect(settings()).toBeInTheDocument()
  })

  it('ignores auto-repeat from a held Escape key', async () => {
    render(
      <ModalWith>
        <AskButton />
      </ModalWith>,
    )
    await userEvent.click(screen.getByRole('button', { name: 'Ask' }))
    fireEvent.keyDown(document.body, { key: 'Escape' })
    expect(confirm()).toBeNull()
    fireEvent.keyDown(document.body, { key: 'Escape', repeat: true })
    expect(settings()).toBeInTheDocument()
  })

  it('ignores Escape while an IME composition is active', () => {
    render(<ModalWith>{null}</ModalWith>)
    fireEvent.keyDown(document.body, { key: 'Escape', isComposing: true })
    expect(settings()).toBeInTheDocument()
  })
})
