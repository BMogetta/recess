import { fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { BonusCallout } from '../BonusCallout'
import { NodeMap } from '../NodeMap'
import { RoundBar } from '../RoundBar'
import { ScoreTable } from '../ScoreTable'
import { SheetGrid } from '../SheetGrid'
import { Track } from '../Track'
import type { CellState, MapNode, SheetCell } from '../types'

const reduced = vi.hoisted(() => ({ value: false }))
vi.mock('motion/react', async importOriginal => {
  const actual = await importOriginal<typeof import('motion/react')>()
  return { ...actual, useReducedMotion: () => reduced.value }
})

beforeEach(() => {
  reduced.value = false
})

const STATES: CellState[] = [
  'empty',
  'available',
  'pending',
  'marked',
  'crossed',
  'bonus',
  'locked',
]

function rowOf(states: CellState[], extra: Partial<SheetCell> = {}): SheetCell[] {
  return states.map((state, col) => ({ id: `c${col}`, row: 0, col, state, ...extra }))
}

describe('SheetGrid', () => {
  it('renders every cell state with words, not only colour', () => {
    render(<SheetGrid label='Plot' rows={1} cols={STATES.length} cells={rowOf(STATES)} />)
    const expected: Record<CellState, { text: string; mark: string | null }> = {
      empty: { text: 'empty', mark: null },
      available: { text: 'available', mark: null },
      pending: { text: 'marked this round', mark: 'check' },
      marked: { text: 'marked', mark: 'check' },
      crossed: { text: 'crossed out', mark: 'cross' },
      bonus: { text: 'bonus', mark: 'star' },
      locked: { text: 'locked', mark: null },
    }
    STATES.forEach((state, col) => {
      const cell = screen.getByRole('button', {
        name: new RegExp(`^Row 1, column ${col + 1}, ${expected[state].text}$`),
      })
      expect(cell).toHaveAttribute('data-state', state)
      const mark = cell.querySelector('[data-mark]')
      expect(mark?.getAttribute('data-mark') ?? null).toBe(expected[state].mark)
    })
    expect(
      screen
        .getByRole('button', { name: /pending|marked this round/ })
        .querySelector('[data-pending]'),
    ).not.toBeNull()
  })

  it('writes numbers into number cells and names the region', () => {
    render(
      <SheetGrid
        label='Harvest'
        rows={1}
        cols={1}
        regions={[{ id: 'h', name: 'Herb bed', tone: 'a' }]}
        cells={[
          { id: 'n', row: 0, col: 0, state: 'pending', kind: 'number', value: 9, region: 'h' },
        ]}
      />,
    )
    const cell = screen.getByRole('button', {
      name: 'Row 1, column 1, Herb bed, marked this round, 9',
    })
    expect(cell).toHaveTextContent('9')
  })

  it('only reports cells the game made available', async () => {
    const user = userEvent.setup()
    const onActivate = vi.fn()
    render(
      <SheetGrid
        label='Plot'
        rows={1}
        cols={3}
        cells={rowOf(['empty', 'available', 'marked'])}
        onActivate={onActivate}
      />,
    )
    await user.click(screen.getByRole('button', { name: /column 1/ }))
    await user.click(screen.getByRole('button', { name: /column 3/ }))
    expect(onActivate).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: /column 2/ }))
    expect(onActivate).toHaveBeenCalledWith(expect.objectContaining({ id: 'c1' }))
  })

  it('navigates with arrows, marks with Enter and erases with Backspace', async () => {
    const user = userEvent.setup()
    const onActivate = vi.fn()
    const onErase = vi.fn()
    const cells: SheetCell[] = [
      { id: 'a', row: 0, col: 0, state: 'available' },
      { id: 'b', row: 0, col: 1, state: 'empty' },
      { id: 'c', row: 1, col: 0, state: 'pending' },
      { id: 'd', row: 1, col: 1, state: 'available' },
    ]
    render(
      <SheetGrid
        label='Plot'
        rows={2}
        cols={2}
        cells={cells}
        onActivate={onActivate}
        onErase={onErase}
      />,
    )
    await user.tab()
    expect(screen.getByRole('button', { name: /Row 1, column 1/ })).toHaveFocus()
    await user.keyboard('{ArrowRight}')
    expect(screen.getByRole('button', { name: /Row 1, column 2/ })).toHaveFocus()
    await user.keyboard('{Enter}')
    expect(onActivate).not.toHaveBeenCalled()
    await user.keyboard('{ArrowDown}')
    await user.keyboard('{Enter}')
    expect(onActivate).toHaveBeenCalledWith(expect.objectContaining({ id: 'd' }))
    await user.keyboard('{ArrowLeft}{Backspace}')
    expect(onErase).toHaveBeenCalledWith(expect.objectContaining({ id: 'c' }))
  })

  it('is inert when read-only', () => {
    const onActivate = vi.fn()
    render(
      <SheetGrid
        label='Plot'
        rows={1}
        cols={1}
        readOnly={true}
        cells={rowOf(['available'])}
        onActivate={onActivate}
      />,
    )
    const cell = screen.getByRole('button')
    expect(cell).toHaveAttribute('tabindex', '-1')
    fireEvent.click(cell)
    expect(onActivate).not.toHaveBeenCalled()
  })
})

describe('Track', () => {
  it('marks the next box, erases a pending one and lights milestones', async () => {
    const user = userEvent.setup()
    const onActivate = vi.fn()
    const onErase = vi.fn()
    const { rerender } = render(
      <Track
        label='Water'
        length={6}
        filled={3}
        available={true}
        milestones={[{ at: 4, label: 'Sprinkler' }]}
        onActivate={onActivate}
        onErase={onErase}
      />,
    )
    await user.click(
      screen.getByRole('button', { name: /Water 4 of 6, available, milestone Sprinkler$/ }),
    )
    expect(onActivate).toHaveBeenCalledTimes(1)
    rerender(
      <Track
        label='Water'
        length={6}
        filled={3}
        pending={1}
        milestones={[{ at: 4, label: 'Sprinkler' }]}
        onActivate={onActivate}
        onErase={onErase}
      />,
    )
    const box = screen.getByRole('button', {
      name: /Water 4 of 6, marked this round, milestone Sprinkler reached/,
    })
    await user.click(box)
    expect(onErase).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('group', { name: 'Water, 4 of 6' })).toBeInTheDocument()
  })
})

describe('NodeMap', () => {
  const nodes: MapNode[] = [
    { id: 'a', x: 10, y: 30, label: 'Gate', state: 'current' },
    { id: 'b', x: 50, y: 30, label: 'Hall', state: 'available' },
    { id: 'c', x: 50, y: 60, label: 'Pit', state: 'locked' },
  ]
  it('moves to the nearest node in a direction and chooses with Enter', async () => {
    const user = userEvent.setup()
    const onActivate = vi.fn()
    render(
      <NodeMap
        label='Cave'
        nodes={nodes}
        paths={[{ id: 'ab', from: 'a', to: 'b', state: 'available' }]}
        onActivate={onActivate}
      />,
    )
    await user.tab()
    expect(screen.getByRole('button', { name: 'Hall, available' })).toHaveFocus()
    await user.keyboard('{ArrowLeft}')
    expect(screen.getByRole('button', { name: 'Gate, you are here' })).toHaveFocus()
    await user.keyboard('{Enter}')
    expect(onActivate).not.toHaveBeenCalled()
    await user.keyboard('{ArrowRight}{Enter}')
    expect(onActivate).toHaveBeenCalledWith(expect.objectContaining({ id: 'b' }))
    expect(screen.getByRole('button', { name: 'Pit, locked' })).toHaveAttribute(
      'aria-disabled',
      'true',
    )
  })
})

describe('RoundBar', () => {
  const players = [
    { id: 'me', name: 'me', ready: false },
    { id: 'a', name: 'ada', ready: false },
    { id: 'b', name: 'lin', ready: true },
  ]
  it('wires Undo and Confirm, gating Confirm on the move being complete', async () => {
    const user = userEvent.setup()
    const onUndo = vi.fn()
    const onConfirm = vi.fn()
    const { rerender } = render(
      <RoundBar
        dice={[]}
        players={players}
        localPlayerId='me'
        pendingCount={1}
        canConfirm={false}
        onUndo={onUndo}
        onConfirm={onConfirm}
      />,
    )
    expect(screen.getByRole('button', { name: 'Confirm' })).toBeDisabled()
    expect(screen.getByText('Waiting for 1 player')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Undo' }))
    expect(onUndo).toHaveBeenCalledTimes(1)
    rerender(
      <RoundBar
        dice={[]}
        players={players}
        localPlayerId='me'
        pendingCount={1}
        canConfirm={true}
        onUndo={onUndo}
        onConfirm={onConfirm}
      />,
    )
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    expect(onConfirm).toHaveBeenCalledTimes(1)
    expect(
      within(screen.getByRole('list', { name: 'Players' })).getByText(/lin/),
    ).toHaveTextContent('ready')
  })
})

describe('BonusCallout', () => {
  it('announces a bonus through a live region', () => {
    const { rerender } = render(<BonusCallout bonus={null} />)
    const live = screen.getByTestId('bonus-announcement')
    expect(live).toHaveAttribute('aria-live', 'polite')
    expect(live).toHaveTextContent('')
    rerender(<BonusCallout bonus={{ id: '1', title: 'Herb bed complete', detail: '+4 points' }} />)
    expect(live).toHaveTextContent('Herb bed complete. +4 points')
  })
})

describe('ScoreTable', () => {
  const players = [
    { id: 'a', name: 'ada' },
    { id: 'b', name: 'lin' },
  ]
  const rows = [
    { id: 'x', label: 'Herbs', points: { a: 5, b: 3 } },
    { id: 'y', label: 'Water', points: { a: 2, b: 7 } },
  ]
  it('is a real table with headers, totals and the winner', () => {
    render(<ScoreTable players={players} rows={rows} />)
    const table = screen.getByRole('table', { name: /Final scores\. lin wins with 10\./ })
    expect(
      within(table)
        .getAllByRole('columnheader')
        .map(h => h.textContent),
    ).toEqual(['Category', 'ada', 'lin'])
    expect(
      within(table)
        .getAllByRole('rowheader')
        .map(h => h.textContent),
    ).toEqual(['Herbs', 'Water', 'Total'])
    expect(within(table).getByText('winner')).toBeInTheDocument()
  })

  it('shows final numbers at once under reduced motion', () => {
    reduced.value = true
    render(<ScoreTable players={players} rows={rows} />)
    const totalRow = screen.getByRole('rowheader', { name: 'Total' }).closest('tr') as HTMLElement
    const cells = within(totalRow).getAllByRole('cell')
    expect(cells[0]).toHaveTextContent('7')
    expect(cells[1]).toHaveTextContent('10')
  })
})
