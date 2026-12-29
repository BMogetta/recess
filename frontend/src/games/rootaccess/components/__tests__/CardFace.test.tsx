import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { CARD_META, type CardName } from '../CardDisplay'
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
})
