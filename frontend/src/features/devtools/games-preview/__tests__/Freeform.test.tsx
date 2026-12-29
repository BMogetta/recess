import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import {
  type CellState,
  composeRings,
  type FreeformCell,
  FreeformSheet,
  groupComplete,
  hexLayout,
  hexNeighbors,
  newlyCompleted,
  ringLayout,
  TINTS,
} from '@/ui/sheet'
import {
  FLOWER_CELLS,
  FLOWER_IDS,
  FLOWER_ROWS,
  flowerCells,
  flowerGroups,
  RING_CELLS_BASE,
} from '../freeformSamples'

describe('hexLayout', () => {
  it('radius 3 gives 37 cells in rows of 4, 5, 6, 7, 6, 5, 4, each centred', () => {
    const cells = hexLayout(3)
    expect(cells).toHaveLength(37)
    const rows = [0, 1, 2, 3, 4, 5, 6].map(r => cells.filter(c => c.row === r))
    expect(rows.map(r => r.length)).toEqual([4, 5, 6, 7, 6, 5, 4])
    const mid = (row: typeof cells) =>
      (Math.min(...row.map(c => c.x)) + Math.max(...row.map(c => c.x))) / 2
    for (const row of rows) expect(mid(row)).toBeCloseTo(mid(rows[3]))
  })

  it('gives the centre six neighbours and a corner three', () => {
    const cells = hexLayout(3)
    expect(hexNeighbors(cells.find(c => c.q === 0 && c.r === 0)!, cells)).toHaveLength(6)
    expect(hexNeighbors(cells.find(c => c.row === 0 && c.index === 0)!, cells)).toHaveLength(3)
  })
})

describe('flower board fixture', () => {
  it('matches the spec: 12 cells in two flowers, 25 in one', () => {
    expect(FLOWER_CELLS).toHaveLength(37)
    expect(FLOWER_CELLS.filter(c => c.groups.length === 2)).toHaveLength(12)
    expect(FLOWER_CELLS.filter(c => c.groups.length === 1)).toHaveLength(25)
    expect(FLOWER_ROWS.map(r => r.length)).toEqual([4, 5, 6, 7, 6, 5, 4])
  })

  it('every flower is its centre plus that centre’s six hex neighbours', () => {
    const axial = FLOWER_CELLS.map(c => ({ ...c, q: c.hex.q, r: c.hex.r }))
    for (const id of FLOWER_IDS) {
      const center = axial.find(c => c.centerOf === id)!
      const expected = [center, ...hexNeighbors(center, axial)].map(c => c.id).sort()
      const members = axial
        .filter(c => c.groups.includes(id))
        .map(c => c.id)
        .sort()
      expect(members).toEqual(expected)
    }
  })

  it('colours D blue and the other centres green, each with a second cue', () => {
    const cells = flowerCells({})
    expect(cells.filter(c => c.tint === 'blue').map(c => c.printLabel)).toEqual(['Flower D center'])
    expect(cells.filter(c => c.tint === 'green')).toHaveLength(6)
    for (const tint of Object.values(TINTS)) {
      expect(tint.glyph).not.toBe('')
      expect(['double', 'dashed']).toContain(tint.ring)
    }
  })
})

describe('group completion over shared cells', () => {
  const marked = (ids: string[]): Record<string, CellState> =>
    Object.fromEntries(ids.map(id => [id, 'marked']))
  const aIds = FLOWER_CELLS.filter(c => c.groups.includes('A')).map(c => c.id)

  it('completes a flower once all seven cells are filled, shared ones included', () => {
    const before = flowerCells(marked(aIds.slice(0, 6)))
    const after = flowerCells(marked(aIds))
    expect(groupComplete('A', before)).toBe(false)
    expect(groupComplete('A', after)).toBe(true)
    expect(newlyCompleted(flowerGroups(new Set()), before, after)).toEqual(['A'])
  })

  it('a shared cell counts toward both flowers it belongs to', () => {
    const shared = FLOWER_CELLS.find(c => c.groups.join('') === 'AB')!
    const bIds = FLOWER_CELLS.filter(c => c.groups.includes('B')).map(c => c.id)
    const cells = flowerCells(marked([...aIds, ...bIds]))
    expect(groupComplete('A', cells)).toBe(true)
    expect(groupComplete('B', cells)).toBe(true)
    const missingShared = flowerCells(marked([...aIds, ...bIds].filter(id => id !== shared.id)))
    expect(groupComplete('A', missingShared)).toBe(false)
    expect(groupComplete('B', missingShared)).toBe(false)
  })
})

describe('rings', () => {
  it('ringLayout spaces points evenly', () => {
    const pts = ringLayout({ x: 0, y: 0 }, 1, 6, 0)
    expect(pts[0].x).toBeCloseTo(1)
    expect(pts[3].x).toBeCloseTo(-1)
  })

  it('composeRings merges crossings into cells shared by exactly two rings', () => {
    const cells = composeRings([
      { id: 'a', center: { x: 0, y: 0 }, radius: 1, count: 6 },
      { id: 'b', center: { x: Math.sqrt(3), y: 0 }, radius: 1, count: 6, startAngle: 30 },
    ])
    expect(cells.filter(c => c.groups.length === 2)).toHaveLength(0)
    // The sample board: 5 rings x 7 cells, 8 crossings shared by two rings.
    expect(RING_CELLS_BASE).toHaveLength(27)
    expect(RING_CELLS_BASE.filter(c => c.groups.length === 2)).toHaveLength(8)
    expect(RING_CELLS_BASE.every(c => c.groups.length <= 2)).toBe(true)
  })
})

function board(states: Record<string, CellState> = {}, extra: Partial<FreeformCell> = {}) {
  return flowerCells(states).map(c => ({ ...c, ...extra }))
}

describe('FreeformSheet', () => {
  const groups = flowerGroups(new Set())

  it('names cells with position, groups, preprint, tint and state', () => {
    render(
      <FreeformSheet
        label='Flowers'
        cells={board()}
        groups={groups}
        width={9}
        height={8}
        cellSize={0.8}
        groupNoun={['flower', 'flowers']}
      />,
    )
    expect(
      screen.getByRole('button', { name: 'Row 3, cell 2, flowers A and C, empty' }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Row 1, cell 1, flower A, empty' }),
    ).toBeInTheDocument()
    const center = screen.getByRole('button', {
      name: 'Row 4, cell 4, flower D, Flower D center, blue, empty',
    })
    expect(center).toHaveAttribute('data-tint', 'blue')
    expect(center).toHaveAttribute('data-ring', 'double')
    expect(center.querySelector('[data-tint-glyph]')).toHaveTextContent('◆')
  })

  it('moves spatially and along hex directions, marks and erases', async () => {
    const user = userEvent.setup()
    const onActivate = vi.fn()
    const onErase = vi.fn()
    const states: Record<string, CellState> = {
      r4c4: 'available',
      r3c4: 'pending',
      r4c5: 'available',
    }
    render(
      <FreeformSheet
        label='Flowers'
        cells={board(states)}
        groups={groups}
        width={9}
        height={8}
        cellSize={0.8}
        groupNoun={['flower', 'flowers']}
        onActivate={onActivate}
        onErase={onErase}
      />,
    )
    await user.tab()
    expect(screen.getByRole('button', { name: /^Row 3, cell 4/ })).toHaveFocus()
    // Down from row 3 cell 4 goes down-right on a hex board: row 4 cell 5.
    await user.keyboard('{ArrowDown}')
    expect(screen.getByRole('button', { name: /^Row 4, cell 5/ })).toHaveFocus()
    await user.keyboard('{ArrowLeft}{Enter}')
    expect(onActivate).toHaveBeenCalledWith(expect.objectContaining({ id: 'r4c4' }))
    // Shift+Up goes up-left: row 3 cell 3.
    await user.keyboard('{Shift>}{ArrowUp}{/Shift}')
    expect(screen.getByRole('button', { name: /^Row 3, cell 3/ })).toHaveFocus()
    await user.keyboard('{ArrowRight}{Backspace}')
    expect(onErase).toHaveBeenCalledWith(expect.objectContaining({ id: 'r3c4' }))
  })

  it('navigates spatially on non-hex boards and ignores unavailable cells', async () => {
    const user = userEvent.setup()
    const onActivate = vi.fn()
    const cells: FreeformCell[] = [
      { id: 'a', x: 1, y: 1, position: 'Cell 1', state: 'available' },
      { id: 'b', x: 3, y: 1.2, position: 'Cell 2', state: 'empty' },
      { id: 'c', x: 3, y: 3, position: 'Cell 3', state: 'available' },
    ]
    render(
      <FreeformSheet
        label='Rings'
        cells={cells}
        width={4}
        height={4}
        cellSize={0.6}
        onActivate={onActivate}
      />,
    )
    await user.tab()
    await user.keyboard('{ArrowRight}{Enter}')
    expect(onActivate).not.toHaveBeenCalled()
    await user.keyboard('{ArrowDown}{Enter}')
    expect(onActivate).toHaveBeenCalledWith(expect.objectContaining({ id: 'c' }))
  })

  it('is inert when read-only', () => {
    render(
      <FreeformSheet
        label='Flowers'
        cells={board({}, { state: 'available' })}
        groups={groups}
        width={9}
        height={8}
        cellSize={0.8}
        readOnly={true}
      />,
    )
    for (const b of screen.getAllByRole('button')) expect(b).toHaveAttribute('tabindex', '-1')
  })
})
