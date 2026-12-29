import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { MapSheet } from '../MapSheet'
import { conditionText, conditionWords, mapEdges, sharedEdge, walkOrder } from '../mapGraph'
import type { MapBlock, MapRoom, MapSpace } from '../types'

function room(
  id: string,
  x: number,
  y: number,
  w: number,
  h: number,
  extra: Partial<MapRoom> = {},
): MapRoom {
  return {
    id,
    kind: 'room',
    name: `Cell ${id}`,
    x,
    y,
    w,
    h,
    neighbors: [],
    state: 'empty',
    ...extra,
  }
}

// a | b touch along x=2; c touches b along y=2; d floats apart.
const A = room('a', 0, 0, 2, 2, { neighbors: ['b'], value: 7 })
const B = room('b', 2, 0, 2, 2)
const C = room('c', 2, 2, 2, 2, { neighbors: [] })
const D = room('d', 6, 0, 2, 2, { neighbors: ['a'] })

describe('map graph', () => {
  it('builds connections only from declared neighbours, never from touching', () => {
    const edges = mapEdges([A, B, C, D])
    expect(edges).toEqual([
      { a: 'a', b: 'b' },
      { a: 'a', b: 'd' },
    ])
    // b and c touch but are not connected.
    expect(sharedEdge(B, C)).not.toBeNull()
    expect(edges.some(e => e.a === 'b' && e.b === 'c')).toBe(false)
  })

  it('finds shared borders and ignores spaces that do not touch', () => {
    expect(sharedEdge(A, B)).toEqual({ x1: 2, y1: 0, x2: 2, y2: 2 })
    expect(sharedEdge(A, D)).toBeNull()
  })

  it('walks Tab order along connections from the start', () => {
    expect(walkOrder([A, B, C, D], mapEdges([A, B, C, D]), 'b')).toEqual(['b', 'a', 'd', 'c'])
  })

  it('renders dice conditions visually and in words', () => {
    expect(conditionText({ kind: 'pair', relation: '=' })).toBe('⚀ = ⚀')
    expect(conditionWords({ kind: 'pair', relation: '=' })).toBe('die equals die')
    expect(conditionText({ kind: 'sum', relation: '>=', target: 9 })).toBe('Σ ≥ 9')
    expect(conditionWords({ kind: 'single', relation: '<=', target: 2 })).toBe('die at most 2')
  })
})

describe('MapSheet', () => {
  it('cuts openings only between connected spaces that touch, and bridges the rest', () => {
    render(<MapSheet label='Map' spaces={[A, B, C, D]} width={8} height={4} />)
    expect(screen.getByTestId('opening-a-b')).toBeInTheDocument()
    expect(screen.queryByTestId('opening-b-c')).toBeNull()
    expect(screen.queryByTestId('opening-a-d')).toBeNull()
    expect(screen.getByTestId('connector-a-d')).toBeInTheDocument()
  })

  it('names spaces with type, value, condition, icons and connections', () => {
    const spaces: MapSpace[] = [
      { ...A, type: 'room', state: 'available', reward: { icon: null, label: 'gem' } },
      {
        ...B,
        condition: { kind: 'pair', relation: '<' },
        action: { icon: null, label: 'key', dice: 1 },
      },
      C,
      D,
    ]
    render(<MapSheet label='Map' spaces={spaces} width={8} height={4} />)
    expect(
      screen.getByRole('button', {
        name: 'Cell a, room, value 7, reward gem, connects to Cell b and Cell d, available',
      }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('button', {
        name: 'Cell b, condition die is less than die, action key with 1 die, connects to Cell a, empty',
      }),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Cell c, empty' })).toBeInTheDocument()
  })

  it('marks block health one box at a time, in order', () => {
    const block = (marked: number, pending = 0): MapBlock => ({
      id: 'm',
      kind: 'block',
      name: 'Moss Lurker',
      type: 'creature',
      x: 0,
      y: 0,
      w: 3,
      h: 3,
      neighbors: [],
      state: 'available',
      accepts: [3, 4],
      health: 5,
      marked,
      pending,
      columns: 2,
      reward: '+1 gem',
    })
    const { rerender, container } = render(
      <MapSheet label='Map' spaces={[block(1)]} width={3} height={3} />,
    )
    const states = () =>
      [...container.querySelectorAll('[data-health-box]')].map(b => b.getAttribute('data-state'))
    expect(states()).toEqual(['marked', 'empty', 'empty', 'empty', 'empty'])
    rerender(<MapSheet label='Map' spaces={[block(1, 1)]} width={3} height={3} />)
    expect(states()).toEqual(['marked', 'pending', 'empty', 'empty', 'empty'])
    expect(
      screen.getByRole('button', {
        name: 'Moss Lurker, creature, accepts 3 or 4, health 2 of 5 marked, reward +1 gem, available',
      }),
    ).toBeInTheDocument()
  })

  it('moves spatially, marks available spaces and erases pending ones', async () => {
    const user = userEvent.setup()
    const onActivate = vi.fn()
    const onErase = vi.fn()
    const spaces: MapSpace[] = [{ ...A, state: 'pending' }, { ...B, state: 'available' }, C, D]
    render(
      <MapSheet
        label='Map'
        spaces={spaces}
        width={8}
        height={4}
        startId='a'
        onActivate={onActivate}
        onErase={onErase}
      />,
    )
    await user.tab()
    expect(screen.getByRole('button', { name: /^Cell a/ })).toHaveFocus()
    await user.keyboard('{Backspace}')
    expect(onErase).toHaveBeenCalledWith(expect.objectContaining({ id: 'a' }))
    await user.keyboard('{ArrowRight}{Enter}')
    expect(onActivate).toHaveBeenCalledWith(expect.objectContaining({ id: 'b' }))
    await user.keyboard('{ArrowDown}{Enter}')
    expect(onActivate).toHaveBeenCalledTimes(1)
  })
})
