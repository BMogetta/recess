import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { i18n } from '@/lib/i18n'
import { CardFace } from '../CardFace'
import { ALL_CARDS, CARD_ART, cardRecord, SALE_RULE_ART, saleRule } from '../cardData'
import { INK_DRAWINGS } from '../inkDrawings'
import { Stamp } from '../Stamp'
import { TallyMarks, tallyPath } from '../TallyMarks'

describe('Central Yard card data', () => {
  it('gives every card its own ink drawing that exists', () => {
    const inks = ALL_CARDS.map(c => CARD_ART[c].ink)
    expect(new Set(inks).size).toBe(ALL_CARDS.length)
    for (const ink of inks) expect(INK_DRAWINGS[ink].length).toBeGreaterThan(0)
  })

  it('tells each sale rule apart by stamp, paper and mount, not by colour', () => {
    const arts = Object.values(SALE_RULE_ART)
    expect(new Set(arts.map(a => a.stamp)).size).toBe(arts.length)
    expect(new Set(arts.map(a => a.paper)).size).toBe(arts.length)
  })

  it('maps cards to their sale rule', () => {
    expect(saleRule('GOOD_TEA')).toBe('basic')
    expect(saleRule('GOOD_PHONE')).toBe('expensive')
    expect(saleRule('UTIL_GUARD')).toBe('favor')
    expect(cardRecord('GOOD_SHIV')).toMatchObject({ stamp: 'box', paper: 'graph', minSale: 2 })
    expect(cardRecord('UTIL_GUARD')).toMatchObject({ stamp: 'oval', mount: 'tag' })
  })

  it('matches the 55-card deck', () => {
    expect(ALL_CARDS.reduce((n, c) => n + CARD_ART[c].copies, 0)).toBe(55)
  })
})

describe('TallyMarks', () => {
  it('draws gates of five plus loose marks', () => {
    // 2 gates (4 strokes and a slash each) and 1 loose stroke.
    expect(tallyPath(11).d.match(/M/g)).toHaveLength(2 * 5 + 1)
    expect(tallyPath(5).d.match(/M/g)).toHaveLength(5)
    expect(tallyPath(0).d).toBe('')
  })

  it('widens with the count', () => {
    expect(tallyPath(10).width).toBeGreaterThan(tallyPath(6).width)
    const { container } = render(<TallyMarks count={8} />)
    expect(container.querySelector('svg')?.getAttribute('data-count')).toBe('8')
  })
})

describe('Stamp', () => {
  it('prints both lines and carries its shape', () => {
    const { container } = render(<Stamp kind='round' main='Basic' sub='Sell 1+' />)
    const stamp = container.firstElementChild as HTMLElement
    expect(stamp.dataset.kind).toBe('round')
    expect(stamp).toHaveTextContent('Basic Sell 1+')
  })
})

describe('CardFace', () => {
  it('names the card and keeps its test id', () => {
    render(<CardFace card='GOOD_CIGS' tid='cigs' />)
    const face = screen.getByTestId('cigs')
    expect(face).toHaveTextContent('Cigarettes')
    expect(face).toHaveAttribute('data-card-face')
    expect(face.dataset.rule).toBe('basic')
  })

  it('stamps the sale rule and the deck count', () => {
    render(<CardFace card='GOOD_PHONE' tid='phone' />)
    const face = screen.getByTestId('phone')
    expect(face).toHaveTextContent('Sell 2+')
    expect(face).toHaveTextContent('Expensive')
    expect(face).toHaveTextContent('6 in deck')
    expect(face.querySelector('[data-paper="graph"]')).not.toBeNull()
  })

  it('hangs favors from a tag with an oval stamp', () => {
    render(<CardFace card='UTIL_GUARD' tid='guard' />)
    const face = screen.getByTestId('guard')
    expect(face).toHaveTextContent('Bribed Guard')
    expect(face.querySelector('[data-kind="oval"]')).not.toBeNull()
  })

  it('follows the language', async () => {
    await i18n.changeLanguage('es')
    try {
      render(<CardFace card='GOOD_CIGS' tid='cigs-es' />)
      expect(screen.getByTestId('cigs-es')).toHaveTextContent('Cigarrillos')
      expect(screen.getByTestId('cigs-es')).toHaveTextContent('10 en el mazo')
    } finally {
      await i18n.changeLanguage('en')
    }
  })
})
