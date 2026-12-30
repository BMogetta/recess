import { act, render, screen, waitFor, within } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { CardHand } from '../CardHand'
import { CardPile } from '../CardPile'
import { CardZone } from '../CardZone'
import { CardTable, type ReducedMotionSetting } from '../table'
import type { CardEntry } from '../types'

interface C {
  name: string
}

const renderCard = (c: C) => <span>{c.name}</span>

// jsdom has no layout. Give each zone a distinct place on screen so the kit
// sees a real distance between where a card was and where it lands.
function fakeRect(el: Element): DOMRect {
  const zone = el.closest('[aria-label]')?.getAttribute('aria-label') ?? ''
  const top = zone === 'Your hand' ? 600 : zone === 'Board' ? 200 : 20
  return {
    left: 100,
    top,
    width: 100,
    height: 140,
    right: 200,
    bottom: top + 140,
    x: 100,
    y: top,
    toJSON: () => ({}),
  }
}

let restore: () => void
beforeEach(() => {
  const spy = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (
    this: Element,
  ) {
    return fakeRect(this)
  })
  restore = () => spy.mockRestore()
})
afterEach(() => restore())

function Table({ reducedMotion = 'never' as ReducedMotionSetting }) {
  const [hand, setHand] = useState<CardEntry<C>[]>([
    { id: 'ace', data: { name: 'Ace' } },
    { id: 'two', data: { name: 'Two' } },
  ])
  const [board, setBoard] = useState<CardEntry<C>[]>([])
  const [deck, setDeck] = useState(3)
  return (
    <CardTable reducedMotion={reducedMotion}>
      <CardPile count={deck} anchorName='deck' />
      <CardZone
        cards={board}
        renderCard={renderCard}
        layout='row'
        label='Board'
        anchorName='board'
      />
      <CardHand
        cards={hand}
        renderCard={renderCard}
        enterFrom='deck'
        onPlay={entry => {
          setHand(h => h.filter(c => c.id !== entry.id))
          setBoard(b => [...b, entry])
        }}
      />
      <button
        type='button'
        onClick={() => {
          setDeck(d => d - 1)
          setHand(h => [...h, { id: 'drawn', data: { name: 'Drawn' } }])
        }}
      >
        draw
      </button>
      <button
        type='button'
        onClick={() => {
          setBoard(b => b.filter(c => c.id !== 'ace'))
          setHand(h => [...h, { id: 'ace', data: { name: 'Ace' } }])
        }}
      >
        take back
      </button>
    </CardTable>
  )
}

function slotOf(text: string, zone = 'Your hand'): HTMLElement {
  const el = within(screen.getByRole('group', { name: zone }))
    .getByText(text)
    .closest('[data-enter]')
  if (!el) throw new Error(`no slot for ${text}`)
  return el as HTMLElement
}

describe('CardTable flights', () => {
  it('keeps a card identity when it moves from the hand to a zone and back', async () => {
    render(<Table />)
    expect(slotOf('Ace')).toHaveAttribute('data-enter', 'fresh')
    act(() => screen.getByRole('button', { name: 'Ace' }).click())
    // Same id seen elsewhere: it travels instead of appearing.
    expect(slotOf('Ace', 'Board')).toHaveAttribute('data-enter', 'move')
    expect(slotOf('Ace', 'Board')).toHaveAttribute('data-flying', 'true')

    // The hand's old instance vanishes at once because the card reappeared.
    const hand = screen.getByRole('group', { name: 'Your hand' })
    await waitFor(() => expect(within(hand).queryByText('Ace')).not.toBeInTheDocument())

    act(() => screen.getByRole('button', { name: 'take back' }).click())
    expect(slotOf('Ace')).toHaveAttribute('data-enter', 'move')
  })

  it('draws new cards out of the deck anchor, starting face-down', () => {
    render(<Table />)
    act(() => screen.getByRole('button', { name: 'draw' }).click())
    const slot = slotOf('Drawn')
    expect(slot).toHaveAttribute('data-enter', 'anchor')
    expect(slot).toHaveAttribute('data-flying', 'true')
    // It travels face-down and turns over only after landing.
    expect(slot.querySelector('[data-facedown]')).toHaveAttribute('data-facedown', 'true')
  })

  it('shows a drawn card face-up at once when reduced motion is on', () => {
    render(<Table reducedMotion='always' />)
    act(() => screen.getByRole('button', { name: 'draw' }).click())
    expect(slotOf('Drawn').querySelector('[data-facedown]')).toHaveAttribute(
      'data-facedown',
      'false',
    )
  })

  it('skips flights when reduced motion is on', () => {
    render(<Table reducedMotion='always' />)
    act(() => screen.getByRole('button', { name: 'Ace' }).click())
    const slot = slotOf('Ace', 'Board')
    expect(slot).toHaveAttribute('data-enter', 'move')
    expect(slot).not.toHaveAttribute('data-flying')
    act(() => screen.getByRole('button', { name: 'draw' }).click())
    expect(slotOf('Drawn')).not.toHaveAttribute('data-flying')
  })
})
