import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { CardHand } from '../CardHand'
import type { CardEntry } from '../types'

interface TestCard {
  name: string
}

const cards: CardEntry<TestCard>[] = [
  { id: 'g', data: { name: 'Guard' }, label: 'Guard' },
  { id: 'p', data: { name: 'Priest' }, label: 'Priest' },
  { id: 'b', data: { name: 'Baron' }, label: 'Baron' },
]

const renderCard = (c: TestCard) => <span>{c.name}</span>

function buttons() {
  return screen.getAllByRole('button')
}

describe('CardHand', () => {
  it('renders every card with a slot test id', () => {
    render(<CardHand cards={cards} renderCard={renderCard} />)
    for (const name of ['Guard', 'Priest', 'Baron']) {
      expect(screen.getByText(name)).toBeInTheDocument()
    }
    expect(screen.getByTestId('card-hand-slot-2')).toBeInTheDocument()
  })

  it('plays directly on click when there is no selection handler', () => {
    const onPlay = vi.fn()
    render(<CardHand cards={cards} renderCard={renderCard} onPlay={onPlay} />)
    fireEvent.click(buttons()[1])
    expect(onPlay).toHaveBeenCalledWith(cards[1])
  })

  it('selects first, then plays the selected card on a second activation', () => {
    const onPlay = vi.fn()
    const onSelect = vi.fn()
    function Harness() {
      const [selected, setSelected] = useState<string | null>(null)
      return (
        <CardHand
          cards={cards}
          renderCard={renderCard}
          selectedId={selected}
          onSelect={e => {
            onSelect(e)
            setSelected(e?.id ?? null)
          }}
          onPlay={onPlay}
        />
      )
    }
    render(<Harness />)
    fireEvent.click(buttons()[2])
    expect(onSelect).toHaveBeenLastCalledWith(cards[2])
    expect(onPlay).not.toHaveBeenCalled()
    expect(buttons()[2]).toHaveAttribute('aria-pressed', 'true')
    fireEvent.click(buttons()[2])
    expect(onPlay).toHaveBeenCalledWith(cards[2])
  })

  it('supports keyboard: arrows move focus, Enter selects and plays, Escape clears', async () => {
    const user = userEvent.setup()
    const onPlay = vi.fn()
    const onSelect = vi.fn()
    function Harness() {
      const [selected, setSelected] = useState<string | null>(null)
      return (
        <CardHand
          cards={cards}
          renderCard={renderCard}
          selectedId={selected}
          onSelect={e => {
            onSelect(e)
            setSelected(e?.id ?? null)
          }}
          onPlay={onPlay}
        />
      )
    }
    render(<Harness />)
    // Roving tabindex: only one card is in the tab order.
    expect(buttons().filter(b => b.tabIndex === 0)).toHaveLength(1)
    await user.tab()
    expect(buttons()[0]).toHaveFocus()
    await user.keyboard('{ArrowRight}')
    expect(buttons()[1]).toHaveFocus()
    await user.keyboard('{Enter}')
    expect(onSelect).toHaveBeenLastCalledWith(cards[1])
    await user.keyboard('{Escape}')
    expect(onSelect).toHaveBeenLastCalledWith(null)
    await user.keyboard('{End}')
    expect(buttons()[2]).toHaveFocus()
    await user.keyboard('{Enter}')
    await user.keyboard('{Enter}')
    expect(onPlay).toHaveBeenCalledWith(cards[2])
  })

  it('ignores input while inactive and for rule-blocked cards', () => {
    const onPlay = vi.fn()
    const { rerender } = render(
      <CardHand cards={cards} renderCard={renderCard} onPlay={onPlay} inactive={true} />,
    )
    expect(screen.queryAllByRole('button')).toHaveLength(0)
    const blocked = cards.map((c, i) => (i === 0 ? { ...c, disabled: true } : c))
    rerender(<CardHand cards={blocked} renderCard={renderCard} onPlay={onPlay} />)
    fireEvent.click(buttons()[0])
    expect(onPlay).not.toHaveBeenCalled()
    fireEvent.click(buttons()[1])
    expect(onPlay).toHaveBeenCalledWith(blocked[1])
  })

  it('renders captions and the empty label', () => {
    const { rerender } = render(
      <CardHand
        cards={cards}
        renderCard={renderCard}
        renderCaption={e => (e.id === 'b' ? 'must play' : null)}
      />,
    )
    // Announced through the hand's live region, shown visually under the card.
    expect(screen.getByRole('status')).toHaveTextContent('must play')
    expect(screen.getAllByText('must play')).toHaveLength(2)
    rerender(<CardHand cards={[]} renderCard={renderCard} emptyLabel='No cards' />)
    expect(screen.getByText('No cards')).toBeInTheDocument()
  })
})
