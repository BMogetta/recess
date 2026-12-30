import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { CARD_META, type CardName } from '../CardDisplay'
import { emblemTitle } from '../CardEmblem'
import { CardFace } from '../CardFace'

const ALL_CARDS: CardName[] = [
  'backdoor',
  'ping',
  'sniffer',
  'buffer_overflow',
  'firewall',
  'reboot',
  'debugger',
  'swap',
  'encrypted_key',
  'root',
]

describe('CardFace', () => {
  it('renders card name and effect', () => {
    render(<CardFace card='ping' />)
    expect(screen.getByText('PING')).toBeInTheDocument()
    expect(screen.getByText(CARD_META.ping.effect)).toBeInTheDocument()
  })

  // The engine forces Encrypted Key only when the hand also holds Reboot or
  // Swap, so the card text must say exactly that.
  it('states the Encrypted Key forced-play rule', () => {
    render(<CardFace card='encrypted_key' />)
    expect(screen.getByText('Must be played if you also hold REBOOT or SWAP.')).toBeInTheDocument()
  })

  it('renders value in header and footer', () => {
    const { container } = render(<CardFace card='sniffer' />)
    const values = container.querySelectorAll('[class*="value"]')
    const valueTexts = Array.from(values).map(el => el.textContent)
    expect(valueTexts).toContain('2')
  })

  it.each(ALL_CARDS)('renders %s without crashing', card => {
    const { container } = render(<CardFace card={card} />)
    expect(container.textContent).toContain(CARD_META[card].label)
    expect(container.textContent).toContain(String(CARD_META[card].value))
  })

  it('only offers line breaks after underscores in card names', () => {
    for (const card of ALL_CARDS) {
      const { container, unmount } = render(<CardFace card={card} />)
      const name = container.querySelector('[class*="name"]') as HTMLElement
      const label = CARD_META[card].label
      // Full name is intact as text, with one <wbr> per underscore and every
      // <wbr> directly preceded by "_", so no break can fall inside a word.
      expect(name.textContent).toBe(label)
      const wbrs = name.querySelectorAll('wbr')
      expect(wbrs).toHaveLength(label.split('_').length - 1)
      for (const wbr of wbrs) {
        expect(wbr.previousSibling?.textContent?.endsWith('_')).toBe(true)
      }
      unmount()
    }
  })

  it.each(ALL_CARDS)('%s has its own emblem with an accessible name', card => {
    render(<CardFace card={card} />)
    const emblem = screen.getByRole('img', { name: emblemTitle(card) })
    expect(emblem.tagName.toLowerCase()).toBe('svg')
  })

  it('gives every card a distinct emblem', () => {
    expect(new Set(ALL_CARDS.map(emblemTitle)).size).toBe(ALL_CARDS.length)
  })

  it('drops the rules text in the compact variant but keeps name, value and emblem', () => {
    const { container } = render(<CardFace card='debugger' compact={true} />)
    expect(screen.queryByText(CARD_META.debugger.effect)).not.toBeInTheDocument()
    expect(container.textContent).toContain('DEBUGGER')
    expect(screen.getByRole('img', { name: emblemTitle('debugger') })).toBeInTheDocument()
  })

  it('marks rank tiers, with the top card on its own tier', () => {
    const tier = (card: CardName) =>
      (render(<CardFace card={card} />).container.firstElementChild as HTMLElement).dataset.tier
    expect(tier('ping')).toBe('low')
    expect(tier('firewall')).toBe('mid')
    expect(tier('swap')).toBe('high')
    expect(tier('root')).toBe('apex')
  })
})
