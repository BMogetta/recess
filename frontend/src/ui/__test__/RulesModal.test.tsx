import { act, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useSettingsStore } from '@/stores/settingsStore'
import { RulesModal } from '../RulesModal'
import { RULES_LAST_GAME_KEY } from '../rulebook/rulesGame'

// Mock focus trap to avoid ref issues in test
vi.mock('@/hooks/useFocusTrap', () => ({
  useFocusTrap: () => ({ current: null }),
}))

describe('RulesModal', () => {
  beforeEach(() => {
    useSettingsStore.setState({ settings: { show_move_hints: true } as any })
    window.sessionStorage.clear()
  })

  it('renders with game tabs', () => {
    render(<RulesModal onClose={vi.fn()} />)
    expect(screen.getByText('Game Rules')).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'TicTacToe' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Root Access' })).toBeInTheDocument()
  })

  it('defaults to first tab (TicTacToe)', () => {
    render(<RulesModal onClose={vi.fn()} />)
    expect(screen.getByText('Objective')).toBeInTheDocument()
    expect(screen.getByText(/three of your marks/i)).toBeInTheDocument()
  })

  it('pre-selects tab when initialGameId is provided', () => {
    render(<RulesModal initialGameId='rootaccess' onClose={vi.fn()} />)
    expect(screen.getByText('Card Reference')).toBeInTheDocument()
    expect(screen.getByText('PING')).toBeInTheDocument()
  })

  it('switches tabs on click', async () => {
    const user = userEvent.setup()
    render(<RulesModal onClose={vi.fn()} />)
    await user.click(screen.getByText('Root Access'))
    expect(screen.getByText('Card Reference')).toBeInTheDocument()
  })

  it('calls onClose when close button is clicked', async () => {
    const user = userEvent.setup()
    const onClose = vi.fn()
    render(<RulesModal onClose={onClose} />)
    await user.click(screen.getByLabelText('Close'))
    expect(onClose).toHaveBeenCalledOnce()
  })

  it('calls onClose when backdrop is clicked', async () => {
    const user = userEvent.setup()
    const onClose = vi.fn()
    render(<RulesModal onClose={onClose} />)
    await user.click(screen.getByLabelText('Close dialog'))
    expect(onClose).toHaveBeenCalledOnce()
  })

  it('falls back to the first game for an unknown initial game', () => {
    render(<RulesModal initialGameId='chess' onClose={vi.fn()} />)
    expect(screen.getByRole('tab', { name: 'TicTacToe' })).toHaveAttribute('aria-selected', 'true')
  })

  it('lists every game as a vertical tab beside a labelled page', () => {
    render(<RulesModal initialGameId='borderwatch' onClose={vi.fn()} />)
    const tablist = screen.getByRole('tablist')
    expect(tablist).toHaveAttribute('aria-orientation', 'vertical')
    expect(within(tablist).getAllByRole('tab')).toHaveLength(5)
    const panel = screen.getByRole('tabpanel', { name: 'Borderwatch' })
    expect(within(panel).getByRole('heading', { name: 'Borderwatch' })).toBeInTheDocument()
  })

  it('remembers the last viewed game for the session', async () => {
    const user = userEvent.setup()
    render(<RulesModal onClose={vi.fn()} />)
    await user.click(screen.getByRole('tab', { name: 'Central Yard' }))
    expect(window.sessionStorage.getItem(RULES_LAST_GAME_KEY)).toBe('centralyard')
  })

  it('filters the index with the search field', async () => {
    const user = userEvent.setup()
    render(<RulesModal onClose={vi.fn()} />)
    await user.type(screen.getByRole('searchbox', { name: 'Find a game' }), 'contain')
    expect(screen.getAllByRole('tab')).toHaveLength(1)
    await user.keyboard('{Enter}')
    expect(screen.getByRole('tab', { name: 'Containment Protocol' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    await user.clear(screen.getByRole('searchbox'))
    await user.type(screen.getByRole('searchbox'), 'zzz')
    expect(screen.queryAllByRole('tab')).toHaveLength(0)
    expect(screen.getByRole('status')).toHaveTextContent('zzz')
  })

  it('moves between games with the arrow keys', async () => {
    const user = userEvent.setup()
    render(<RulesModal onClose={vi.fn()} />)
    screen.getByRole('tab', { name: 'TicTacToe' }).focus()
    await user.keyboard('{ArrowDown}')
    expect(screen.getByRole('tab', { name: 'Root Access' })).toHaveFocus()
    expect(screen.getByRole('tab', { name: 'Root Access' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    await user.keyboard('{End}')
    expect(screen.getByRole('tab', { name: 'Containment Protocol' })).toHaveFocus()
  })

  it('tags the game of the current page', () => {
    render(<RulesModal initialGameId='rootaccess' contextGameId='rootaccess' onClose={vi.fn()} />)
    expect(screen.getByRole('tab', { name: /Root Access/ })).toHaveTextContent('Playing now')
    expect(screen.getByRole('tabpanel')).toHaveTextContent('Playing now')
  })

  describe('compact (768px and below)', () => {
    const original = window.matchMedia
    beforeEach(() => {
      window.matchMedia = vi.fn().mockImplementation((query: string) => ({
        matches: query === '(max-width: 768px)',
        media: query,
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
      }))
    })
    afterEach(() => {
      window.matchMedia = original
    })

    it('collapses the index into a picker that opens a listbox popover', async () => {
      const user = userEvent.setup()
      render(<RulesModal initialGameId='centralyard' onClose={vi.fn()} />)
      expect(screen.queryByRole('tablist')).toBeNull()
      const picker = screen.getByTestId('rules-game-picker')
      expect(picker).toHaveTextContent('Central Yard')
      expect(picker).toHaveTextContent('3 of 5')
      await user.click(picker)
      const listbox = screen.getByRole('listbox', { name: 'Games' })
      await user.click(within(listbox).getByRole('option', { name: 'Borderwatch' }))
      expect(screen.queryByRole('listbox')).toBeNull()
      expect(picker).toHaveTextContent('Borderwatch')
      expect(screen.getByRole('region', { name: 'Borderwatch' })).toBeInTheDocument()
      await act(async () => {})
    })
  })
})
