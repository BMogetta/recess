import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { i18n } from '@/lib/i18n'
import en from '@/locales/en.json' with { type: 'json' }
import { CARD_META, type CardName } from '../CardDisplay'
import { RootAccessRules } from '../Rules'

describe('RootAccessRules', () => {
  afterEach(async () => {
    await i18n.changeLanguage('en')
  })

  it('renders all sections', () => {
    render(<RootAccessRules />)
    expect(screen.getByText('Objective')).toBeInTheDocument()
    expect(screen.getByText('Turn Flow')).toBeInTheDocument()
    expect(screen.getByText('Win Conditions')).toBeInTheDocument()
    expect(screen.getByText('Card Reference')).toBeInTheDocument()
    expect(screen.getByText('Special Rules')).toBeInTheDocument()
  })

  it('renders all 10 cards in the reference table', () => {
    render(<RootAccessRules />)
    const allCards = Object.keys(CARD_META) as CardName[]
    for (const card of allCards) {
      expect(screen.getAllByText(CARD_META[card].label).length).toBeGreaterThanOrEqual(1)
    }
  })

  it('renders card effects', () => {
    render(<RootAccessRules />)
    expect(screen.getByText(CARD_META.ping.effect)).toBeInTheDocument()
    expect(screen.getByText(CARD_META.root.effect)).toBeInTheDocument()
  })

  // The table and the card faces must not drift apart.
  it('uses the card-face effect text in English', () => {
    for (const card of Object.keys(CARD_META) as CardName[]) {
      expect(en.rootaccess.cardEffects[card]).toBe(CARD_META[card].effect)
    }
  })

  it('renders the section texts, not raw keys', () => {
    render(<RootAccessRules />)
    expect(screen.getByText(en.rootaccess.drawCard)).toBeInTheDocument()
    expect(screen.getByText(en.rootaccess.winSharedGoal)).toBeInTheDocument()
    expect(screen.getByText(en.rootaccess.ruleEncrypted)).toBeInTheDocument()
    expect(screen.queryByText(/^rootaccess\./)).not.toBeInTheDocument()
  })

  it('translates the tables in Spanish', async () => {
    await i18n.changeLanguage('es')
    render(<RootAccessRules />)
    expect(screen.getByText('Tokens para ganar')).toBeInTheDocument()
    expect(screen.getByText('Debe jugarse si también tenés REBOOT o SWAP.')).toBeInTheDocument()
  })

  it('renders tokens-to-win table', () => {
    render(<RootAccessRules />)
    expect(screen.getByText('Tokens to win')).toBeInTheDocument()
  })

  it('highlights cards in hand', () => {
    const { container } = render(<RootAccessRules handCards={['ping', 'root']} />)
    const highlightedRows = container.querySelectorAll('[class*="inHand"]')
    expect(highlightedRows.length).toBe(2)
  })

  it('does not highlight cards when handCards is empty', () => {
    const { container } = render(<RootAccessRules handCards={[]} />)
    const highlightedRows = container.querySelectorAll('[class*="inHand"]')
    expect(highlightedRows.length).toBe(0)
  })
})
