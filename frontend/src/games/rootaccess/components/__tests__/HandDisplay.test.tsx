import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import type { CardName } from '../CardDisplay'
import { HandDisplay } from '../HandDisplay'

describe('HandDisplay', () => {
  it('renders all cards in hand', () => {
    render(
      <HandDisplay
        cards={['ping', 'sniffer'] as CardName[]}
        selectedCard={null}
        disabled={false}
        onSelect={vi.fn()}
      />,
    )
    expect(screen.getByText('PING')).toBeInTheDocument()
    expect(screen.getByText('SNIFFER')).toBeInTheDocument()
  })

  it('shows empty message when hand is empty', () => {
    render(<HandDisplay cards={[]} selectedCard={null} disabled={false} onSelect={vi.fn()} />)
    expect(screen.getByText('No cards in hand')).toBeInTheDocument()
  })

  it('calls onSelect with the clicked card', async () => {
    const user = userEvent.setup()
    const onSelect = vi.fn()
    render(
      <HandDisplay
        cards={['ping', 'backdoor'] as CardName[]}
        selectedCard={null}
        disabled={false}
        onSelect={onSelect}
      />,
    )
    const cards = screen.getAllByTestId('card')
    await user.click(cards[0])
    expect(onSelect).toHaveBeenCalledWith('ping', 'ping-0')
  })

  it('does not call onSelect when disabled', async () => {
    const user = userEvent.setup()
    const onSelect = vi.fn()
    render(
      <HandDisplay
        cards={['ping', 'backdoor'] as CardName[]}
        selectedCard={null}
        disabled={true}
        onSelect={onSelect}
      />,
    )
    // Cards are still rendered but disabled — clicking should not fire
    const cards = screen.getAllByTestId('card')
    await user.click(cards[0])
    expect(onSelect).not.toHaveBeenCalled()
  })

  it('shows ENCRYPTED_KEY must play label for blocked cards', () => {
    render(
      <HandDisplay
        cards={['swap', 'encrypted_key'] as CardName[]}
        selectedCard={null}
        disabled={false}
        onSelect={vi.fn()}
        blockedCards={['swap']}
      />,
    )
    expect(screen.getByRole('status')).toHaveTextContent('Must play ENCRYPTED_KEY')
  })

  it('does not call onSelect for blocked cards', async () => {
    const user = userEvent.setup()
    const onSelect = vi.fn()
    render(
      <HandDisplay
        cards={['swap', 'encrypted_key'] as CardName[]}
        selectedCard={null}
        disabled={false}
        onSelect={onSelect}
        blockedCards={['swap']}
      />,
    )
    // Swap is blocked (disabled), encrypted_key is playable
    const cards = screen.getAllByTestId('card')
    // Click the blocked swap — should not fire
    await user.click(cards[0])
    expect(onSelect).not.toHaveBeenCalled()

    // Click encrypted_key — should fire
    await user.click(cards[1])
    expect(onSelect).toHaveBeenCalledWith('encrypted_key', 'encrypted_key-1')
  })

  it('selects by id so duplicates are told apart, and plays on a second activation', async () => {
    const user = userEvent.setup()
    const onSelect = vi.fn()
    const onPlay = vi.fn()
    const { rerender } = render(
      <HandDisplay
        cards={['ping', 'ping'] as CardName[]}
        ids={['a', 'b']}
        selectedCard={null}
        disabled={false}
        onSelect={onSelect}
        onPlay={onPlay}
      />,
    )
    await user.click(screen.getAllByTestId('card')[1])
    expect(onSelect).toHaveBeenCalledWith('ping', 'b')
    rerender(
      <HandDisplay
        cards={['ping', 'ping'] as CardName[]}
        ids={['a', 'b']}
        selectedCard='ping'
        selectedId='b'
        disabled={false}
        onSelect={onSelect}
        onPlay={onPlay}
      />,
    )
    const cards = screen.getAllByTestId('card')
    expect(cards[0]).not.toHaveAttribute('aria-pressed')
    expect(cards[1]).toHaveAttribute('aria-pressed', 'true')
    await user.click(cards[1])
    expect(onPlay).toHaveBeenCalledWith('ping', 'b')
  })
})
