import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { i18n } from '@/lib/i18n'
import en from '@/locales/en.json' with { type: 'json' }
import es from '@/locales/es.json' with { type: 'json' }
import { CARD_META, type CardName } from '../CardDisplay'
import { emblemTitleKey } from '../CardEmblem'
import { CardFace } from '../CardFace'

const emblemTitle = (card: CardName) => i18n.t(emblemTitleKey(card))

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
  afterEach(async () => {
    await i18n.changeLanguage('en')
  })

  it('renders card name and effect', () => {
    render(<CardFace card='ping' />)
    expect(screen.getByText('PING')).toBeInTheDocument()
    expect(screen.getByText(en.rootaccess.cardEffects.ping)).toBeInTheDocument()
  })

  // Card names stay in English; the rules text and the emblem name follow the locale.
  it('prints the rules text and emblem name in Spanish', async () => {
    await i18n.changeLanguage('es')
    render(<CardFace card='ping' />)
    expect(screen.getByText('PING')).toBeInTheDocument()
    expect(screen.getByText(es.rootaccess.cardEffects.ping)).toBeInTheDocument()
    expect(screen.getByRole('img', { name: es.rootaccess.emblems.ping })).toBeInTheDocument()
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
    expect(screen.queryByText(en.rootaccess.cardEffects.debugger)).not.toBeInTheDocument()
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
