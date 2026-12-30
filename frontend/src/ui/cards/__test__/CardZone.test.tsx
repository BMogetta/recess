import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { CardZone } from '../CardZone'
import type { CardEntry } from '../types'

interface TestCard {
  name: string
}

const entries: CardEntry<TestCard>[] = [
  { id: 'a', data: { name: 'Guard' } },
  { id: 'b', data: { name: 'Priest' }, faceDown: true },
]

function renderTestZone(overrides = {}) {
  const defaults = {
    cards: entries,
    renderCard: (c: TestCard) => <span>{c.name}</span>,
  }
  return render(<CardZone<TestCard> {...defaults} {...overrides} />)
}

describe('CardZone', () => {
  it('renders all cards', () => {
    renderTestZone()
    expect(screen.getByText('Guard')).toBeInTheDocument()
    expect(screen.getByText('Priest')).toBeInTheDocument()
  })

  it('renders with pile layout by default', () => {
    renderTestZone()
    expect(screen.getByTestId('card-zone')).toHaveAttribute('data-layout', 'pile')
  })

  it('renders with spread layout', () => {
    renderTestZone({ layout: 'spread' })
    expect(screen.getByTestId('card-zone')).toHaveAttribute('data-layout', 'spread')
  })

  it('renders empty zone without errors', () => {
    renderTestZone({ cards: [] })
    expect(screen.getByTestId('card-zone')).toBeInTheDocument()
  })

  it('renders with stack layout', () => {
    renderTestZone({ layout: 'stack' })
    expect(screen.getByTestId('card-zone')).toHaveAttribute('data-layout', 'stack')
  })

  it('only renders the newest cards of a pile but counts all of them', () => {
    const many = Array.from({ length: 9 }, (_, i) => ({ id: `c${i}`, data: { name: `Card ${i}` } }))
    renderTestZone({ cards: many, maxVisible: 3, showCount: true })
    expect(screen.getAllByTestId('card')).toHaveLength(3)
    expect(screen.getByText('Card 8')).toBeInTheDocument()
    expect(screen.queryByText('Card 0')).not.toBeInTheDocument()
    expect(screen.getByText('9')).toBeInTheDocument()
  })

  it('makes cards clickable with onCardClick', () => {
    const onCardClick = vi.fn()
    renderTestZone({ onCardClick })
    fireEvent.click(screen.getAllByRole('button')[0])
    expect(onCardClick).toHaveBeenCalledWith(entries[0])
  })

  it('respects per-card faceDown state', () => {
    renderTestZone()
    const cards = screen.getAllByTestId('card')
    // First card is face-up: its face is readable content, not an image
    expect(cards[0]).not.toHaveAttribute('aria-label')
    expect(cards[0]).toHaveTextContent('Guard')
    // Second card has faceDown: true
    expect(cards[1]).toHaveAttribute('aria-label', 'Face-down card')
  })
})
