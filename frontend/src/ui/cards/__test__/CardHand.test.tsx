import { HotkeyManager, HotkeysProvider } from '@tanstack/react-hotkeys'
import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { CardHand } from '../CardHand'
import { HAND_HOTKEYS } from '../shortcuts'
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

/** Hand with selection state owned by the test, like a game would. */
function SelectableHand({
  onSelect,
  onPlay,
}: {
  onSelect: (e: CardEntry<TestCard> | null) => void
  onPlay: (e: CardEntry<TestCard>) => void
}) {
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

/** Hand whose order the test owns, like a game using useHandOrder. */
function ReorderHand({ onReorder }: { onReorder: (id: string, to: number) => void }) {
  const [order, setOrder] = useState(cards)
  return (
    <CardHand
      cards={order}
      renderCard={renderCard}
      onPlay={() => {}}
      onReorder={(id, to) => {
        onReorder(id, to)
        setOrder(o => {
          const card = o.find(c => c.id === id) as CardEntry<TestCard>
          const rest = o.filter(c => c.id !== id)
          rest.splice(to, 0, card)
          return rest
        })
      }}
      movedLabel={(p, n) => `Moved to ${p} of ${n}`}
      toolbar={<button type='button'>Sort</button>}
    />
  )
}

/** Hand with a multi-selection owned by the test. */
function MultiHand({ onPlay }: { onPlay: () => void }) {
  const [ids, setIds] = useState<string[]>([])
  return (
    <CardHand
      cards={cards}
      renderCard={renderCard}
      selectedIds={ids}
      onSelect={e =>
        setIds(prev =>
          !e ? [] : prev.includes(e.id) ? prev.filter(i => i !== e.id) : [...prev, e.id],
        )
      }
      onPlay={onPlay}
    />
  )
}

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
    render(<SelectableHand onSelect={onSelect} onPlay={onPlay} />)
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
    render(<SelectableHand onSelect={onSelect} onPlay={onPlay} />)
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

  it('supports multi-select through selectedIds', async () => {
    const user = userEvent.setup()
    const onPlay = vi.fn()
    render(<MultiHand onPlay={onPlay} />)
    await user.click(buttons()[0])
    await user.click(buttons()[2])
    expect(buttons().map(b => b.getAttribute('aria-pressed'))).toEqual(['true', null, 'true'])
    // Activating a selected card toggles it off instead of playing it.
    await user.click(buttons()[0])
    expect(buttons()[0]).not.toHaveAttribute('aria-pressed')
    expect(onPlay).not.toHaveBeenCalled()
    fireEvent.keyDown(buttons()[2], { key: 'Escape' })
    expect(buttons()[2]).not.toHaveAttribute('aria-pressed')
  })

  describe('inspecting a card', () => {
    // The inspected card takes the dropdown layer token; others a number.
    const z = (i: number) => {
      const v = screen.getByTestId(`card-hand-slot-${i}`).style.zIndex
      return v === 'var(--z-dropdown)' ? 1000 : Number(v)
    }
    const hover = (i: number, pointerType = 'mouse') => {
      const slot = screen.getByTestId(`card-hand-slot-${i}`)
      const event = new Event('pointerover', { bubbles: true })
      Object.defineProperty(event, 'pointerType', { value: pointerType })
      fireEvent(slot, event)
    }

    it('raises a hovered card above a selected neighbour', () => {
      render(<SelectableHand onSelect={vi.fn()} onPlay={vi.fn()} />)
      fireEvent.click(buttons()[2])
      hover(0)
      expect(z(0)).toBeGreaterThan(z(2))
    })

    it('ignores touch hover', () => {
      render(<CardHand cards={cards} renderCard={renderCard} />)
      hover(1, 'touch')
      expect(z(1)).toBe(2)
    })

    it('inspects the focused card and forgets it once it leaves the hand', () => {
      const onPlay = vi.fn()
      const { rerender } = render(
        <CardHand cards={cards} renderCard={renderCard} onPlay={onPlay} />,
      )
      fireEvent.focus(buttons()[1])
      expect(z(1)).toBeGreaterThan(z(0))
      rerender(
        <CardHand
          cards={cards.filter(c => c.id !== 'p')}
          renderCard={renderCard}
          onPlay={onPlay}
        />,
      )
      // Baron moved into slot 1: it is not inspected just for taking the place.
      const baron = document.querySelector('[data-card-id="b"]')
      expect(Number((baron as HTMLElement).style.zIndex)).toBe(2)
    })
  })

  describe('reordering', () => {
    it('moves the focused card with Alt + arrows, keeps focus on it and announces it', async () => {
      const onReorder = vi.fn()
      render(<ReorderHand onReorder={onReorder} />)
      const guard = screen.getByRole('button', { name: /Guard/ })
      guard.focus()
      fireEvent.keyDown(guard, { key: 'ArrowRight', altKey: true })
      expect(onReorder).toHaveBeenCalledWith('g', 1)
      const order = [...document.querySelectorAll('[data-card-id]')].map(el =>
        el.getAttribute('data-card-id'),
      )
      expect(order).toEqual(['p', 'g', 'b'])
      expect(document.activeElement).toBe(screen.getByRole('button', { name: /Guard/ }))
      expect(await screen.findByText('Moved to 2 of 3')).toBeInTheDocument()
    })

    it('does nothing past the ends and keeps plain arrows for moving focus', () => {
      const onReorder = vi.fn()
      render(<ReorderHand onReorder={onReorder} />)
      const guard = screen.getByRole('button', { name: /Guard/ })
      fireEvent.keyDown(guard, { key: 'ArrowLeft', altKey: true })
      fireEvent.keyDown(guard, { key: 'ArrowRight' })
      expect(onReorder).not.toHaveBeenCalled()
    })

    it('renders the toolbar only for a hand with cards', () => {
      const { unmount } = render(<ReorderHand onReorder={vi.fn()} />)
      expect(screen.getByRole('button', { name: 'Sort' })).toBeInTheDocument()
      unmount()
      render(
        <CardHand
          cards={[]}
          renderCard={renderCard}
          toolbar={<button type='button'>Sort</button>}
        />,
      )
      expect(screen.queryByRole('button', { name: 'Sort' })).not.toBeInTheDocument()
    })

    it('reserves the strip for the toolbar only while it is shown', () => {
      const { unmount } = render(<ReorderHand onReorder={vi.fn()} />)
      expect(screen.getByTestId('card-hand')).toHaveAttribute('data-toolbar', 'true')
      unmount()
      render(<CardHand cards={cards} renderCard={renderCard} />)
      expect(screen.getByTestId('card-hand')).not.toHaveAttribute('data-toolbar')
    })

    it('keeps cards focusable and reorderable off-turn, but not playable', () => {
      const onReorder = vi.fn()
      const onPlay = vi.fn()
      render(
        <CardHand
          cards={cards}
          renderCard={renderCard}
          onPlay={onPlay}
          inactive={true}
          onReorder={onReorder}
          reorderHint='Use Alt and arrows'
        />,
      )
      const guard = screen.getByRole('button', { name: /Guard/ })
      expect(guard).toHaveAttribute('aria-disabled', 'true')
      fireEvent.click(guard)
      expect(onPlay).not.toHaveBeenCalled()
      fireEvent.keyDown(guard, { key: 'ArrowRight', altKey: true })
      expect(onReorder).toHaveBeenCalledWith('g', 1)
      expect(screen.getByRole('group')).toHaveAccessibleDescription('Use Alt and arrows')
    })
  })
})

describe('CardHand number keys', () => {
  afterEach(() => HotkeyManager.resetInstance())

  it('selects the card at that position, then plays it on a second press', async () => {
    const user = userEvent.setup()
    const onSelect = vi.fn()
    const onPlay = vi.fn()
    render(<SelectableHand onSelect={onSelect} onPlay={onPlay} />)
    await user.keyboard('2')
    expect(onSelect).toHaveBeenLastCalledWith(cards[1])
    await user.keyboard('2')
    expect(onPlay).toHaveBeenCalledWith(cards[1])
  })

  it('ignores a number past the end of the hand, and an inactive hand', async () => {
    const user = userEvent.setup()
    const onPlay = vi.fn()
    const { unmount } = render(<CardHand cards={cards} renderCard={renderCard} onPlay={onPlay} />)
    await user.keyboard('4')
    expect(onPlay).not.toHaveBeenCalled()
    unmount()
    render(<CardHand cards={cards} renderCard={renderCard} onPlay={onPlay} inactive={true} />)
    await user.keyboard('1')
    expect(onPlay).not.toHaveBeenCalled()
  })

  it('skips a disabled card', async () => {
    const user = userEvent.setup()
    const onPlay = vi.fn()
    const withDisabled = cards.map((c, i) => (i === 0 ? { ...c, disabled: true } : c))
    render(<CardHand cards={withDisabled} renderCard={renderCard} onPlay={onPlay} />)
    await user.keyboard('1')
    expect(onPlay).not.toHaveBeenCalled()
    await user.keyboard('3')
    expect(onPlay).toHaveBeenCalledWith(withDisabled[2])
  })

  it('leaves an arrow bound to a hand key with the focused card', async () => {
    const user = userEvent.setup()
    const onPlay = vi.fn()
    render(
      <HotkeysProvider appHotkeys={HAND_HOTKEYS} customHotkeys={{ 'hand.card1': 'ArrowRight' }}>
        <CardHand cards={cards} renderCard={renderCard} onPlay={onPlay} />
      </HotkeysProvider>,
    )
    screen.getAllByRole('button')[0].focus()
    await user.keyboard('{ArrowRight}')
    expect(onPlay).not.toHaveBeenCalled()
  })

  it('leaves number keys to a text input', async () => {
    const user = userEvent.setup()
    const onPlay = vi.fn()
    render(
      <>
        <input aria-label='Message' />
        <CardHand cards={cards} renderCard={renderCard} onPlay={onPlay} />
      </>,
    )
    await user.click(screen.getByRole('textbox', { name: 'Message' }))
    await user.keyboard('1')
    expect(onPlay).not.toHaveBeenCalled()
    expect(screen.getByRole('textbox', { name: 'Message' })).toHaveValue('1')
  })
})
