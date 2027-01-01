import { act, render, renderHook, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { RevealDialog } from '../RevealDialog'
import { useRevealQueue } from '../useRevealQueue'

describe('RevealDialog', () => {
  it('is a labelled modal dialog with the reveal in words', () => {
    render(
      <RevealDialog
        title="You sniffed ada's card"
        art={<span>art</span>}
        caption='SWAP'
        onClose={() => {}}
      />,
    )
    const dialog = screen.getByRole('dialog', { name: "You sniffed ada's card" })
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    expect(dialog).toHaveAccessibleDescription('SWAP')
    expect(screen.getByText('Only you see this')).toBeInTheDocument()
  })

  it('takes focus on its close button and closes on click or Escape', async () => {
    const user = userEvent.setup()
    const onClose = vi.fn()
    render(<RevealDialog title='Seen' caption='SWAP' onClose={onClose} />)
    const close = screen.getByRole('button', { name: 'Got it' })
    expect(close).toHaveFocus()
    await user.click(close)
    await user.keyboard('{Escape}')
    expect(onClose).toHaveBeenCalledTimes(2)
  })

  it('says how many reveals wait behind this one', () => {
    render(<RevealDialog title='Seen' caption='SWAP' waiting={2} onClose={() => {}} />)
    expect(screen.getByText('2 more reveals after this one')).toBeInTheDocument()
  })
})

type Item = { key: string; card: string } | null

describe('useRevealQueue', () => {
  it('keeps a reveal after the state that carried it is gone', () => {
    const { result, rerender } = renderHook(
      ({ incoming }: { incoming: Item }) => useRevealQueue(incoming),
      { initialProps: { incoming: { key: 'r1:3', card: 'swap' } as Item } },
    )
    expect(result.current.current?.card).toBe('swap')
    // The next move drops the reveal from the state.
    rerender({ incoming: null })
    rerender({ incoming: null })
    expect(result.current.current?.card).toBe('swap')
    act(() => result.current.dismiss())
    expect(result.current.current).toBeNull()
  })

  it('queues a second reveal behind the first', () => {
    const { result, rerender } = renderHook(
      ({ incoming }: { incoming: Item }) => useRevealQueue(incoming),
      { initialProps: { incoming: { key: 'a', card: 'swap' } as Item } },
    )
    rerender({ incoming: { key: 'b', card: 'root' } })
    expect(result.current.current?.key).toBe('a')
    expect(result.current.waiting).toBe(1)
    act(() => result.current.dismiss())
    expect(result.current.current?.key).toBe('b')
    // The same reveal seen again is not queued a second time.
    rerender({ incoming: { key: 'b', card: 'root' } })
    act(() => result.current.dismiss())
    expect(result.current.current).toBeNull()
  })
})
