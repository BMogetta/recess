import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { CardBack } from '../CardBack'
import { CardFace } from '../CardFace'
import { ALL_CARDS, cardRecord, FACTION_ARMS, ORDER_SEALS } from '../cardData'
import { CHARGES, DIVISIONS, SEAL_MARKS } from '../heraldry'
import { Shield } from '../Shield'
import { FACTIONS, ORDER_CARDS } from '../types'

describe('Borderwatch card data', () => {
  it('resolves every card to a record', () => {
    expect(ALL_CARDS).toHaveLength(6 * 9 + ORDER_CARDS.length)
    for (const card of ALL_CARDS) expect(cardRecord(card)).not.toBeNull()
    expect(cardRecord('NOPE_1')).toBeNull()
  })

  it('gives each faction a division and a charge of its own, both drawn', () => {
    const arms = FACTIONS.map(f => FACTION_ARMS[f])
    expect(new Set(arms.map(a => a.division)).size).toBe(FACTIONS.length)
    expect(new Set(arms.map(a => a.charge)).size).toBe(FACTIONS.length)
    expect(new Set(arms.map(a => a.suit)).size).toBe(FACTIONS.length)
    for (const a of arms) {
      expect(DIVISIONS[a.division]).toMatch(/^M/)
      const charge = CHARGES[a.charge]
      expect(charge.fill ?? charge.line).toBeTruthy()
    }
  })

  it('gives each order a seal mark of its own, and the deck back another', () => {
    const marks = ORDER_CARDS.map(o => ORDER_SEALS[o])
    expect(new Set(marks).size).toBe(ORDER_CARDS.length)
    expect(marks).not.toContain('tower')
    for (const m of [...marks, 'tower' as const]) {
      expect(SEAL_MARKS[m].fill ?? SEAL_MARKS[m].line).toBeTruthy()
    }
  })

  it('marks the wild orders, which carry a pennant', () => {
    expect(cardRecord('ORD_CHAMPION')).toMatchObject({ type: 'order', wild: true })
    expect(cardRecord('ORD_AMBUSH')).toMatchObject({ type: 'order', wild: false })
  })
})

describe('Shield', () => {
  it('draws the given division and charge', () => {
    const { container } = render(<Shield division='saltire' charge='star' />)
    const svg = container.querySelector('svg') as SVGElement
    expect(svg.dataset.division).toBe('saltire')
    expect(svg.dataset.charge).toBe('star')
    const clip = svg.querySelector('clipPath')?.id
    expect(clip).toMatch(/^bw-shield-[\w-]+$/)
  })
})

describe('CardFace', () => {
  it('names a troop for screen readers and prints its parts', () => {
    render(<CardFace card='EMERALD_4' tid='t' />)
    const face = screen.getByTestId('t')
    expect(face).toHaveAttribute('data-card-face')
    expect(face.dataset.faction).toBe('emerald')
    expect(face).toHaveTextContent('Emerald 4')
    expect(face).toHaveTextContent('Rangers')
    expect(face.querySelector('[data-division="pale"][data-charge="pine"]')).not.toBeNull()
  })

  it('draws an order as a sealed scroll with its mark and effect', () => {
    render(<CardFace card='ORD_SCOUT' tid='o' />)
    const face = screen.getByTestId('o')
    expect(face.querySelector('[data-mark="eye"]')).not.toBeNull()
    expect(face).toHaveTextContent('Scout Report')
    expect(face).toHaveTextContent('Draw 3, return 2')
    expect(face).not.toHaveAttribute('data-wild')
  })

  it('gives a wild order its value range', () => {
    render(<CardFace card='ORD_SQUIRE' tid='w' />)
    expect(screen.getByTestId('w')).toHaveAttribute('data-wild')
    expect(screen.getByTestId('w')).toHaveTextContent('1-3')
  })

  it('draws a different back per deck', () => {
    const { container } = render(
      <>
        <CardBack deck='troop' />
        <CardBack deck='order' />
      </>,
    )
    expect(container.querySelector('[data-deck="troop"]')).not.toBeNull()
    expect(container.querySelector('[data-deck="order"] [data-mark="tower"]')).not.toBeNull()
  })
})
