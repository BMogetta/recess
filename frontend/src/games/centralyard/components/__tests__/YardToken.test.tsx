import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { GOODS } from '../types'
import {
  BonusPile,
  EarnedTokens,
  GOODS_TOKEN_SHAPES,
  GoodsStackPile,
  SealTrack,
  SUPPLY_LAYERS,
  supplyLayers,
  YardControlToken,
} from '../YardToken'

const reduced = vi.hoisted(() => ({ value: false }))
vi.mock('@/hooks/useMotionPreference', () => ({
  useReducedMotionPreference: () => reduced.value,
}))

const fresh = () => document.querySelectorAll('[data-fresh]')

describe('yard tokens', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    reduced.value = false
  })
  afterEach(() => vi.useRealTimers())

  it('gives every good its own chit outline', () => {
    const shapes = GOODS.map(g => GOODS_TOKEN_SHAPES[g])
    expect(new Set(shapes).size).toBe(GOODS.length)
  })

  it('stamps only seals won after mount, then settles', () => {
    const { rerender } = render(<SealTrack count={0} total={2} label='Seals: 0 of 2' tid='s' />)
    expect(screen.getByRole('img', { name: 'Seals: 0 of 2' })).toBeInTheDocument()
    expect(document.querySelectorAll('[data-kind="seal-open"]')).toHaveLength(2)
    rerender(<SealTrack count={1} total={2} label='Seals: 1 of 2' tid='s' />)
    expect(fresh()).toHaveLength(1)
    act(() => vi.advanceTimersByTime(1000))
    expect(fresh()).toHaveLength(0)
  })

  it('skips the stamp when motion is reduced', () => {
    reduced.value = true
    const { rerender } = render(<SealTrack count={0} total={2} label='x' tid='s' />)
    rerender(<SealTrack count={1} total={2} label='x' tid='s' />)
    expect(fresh()).toHaveLength(0)
  })

  it('drops in only the tokens just earned and hides an empty row', () => {
    const goods = [{ good: 'GOOD_TEA' as const, value: 5 }]
    const { rerender, container } = render(<EarnedTokens goods={[]} bonus={[]} label='x' />)
    expect(container).toBeEmptyDOMElement()
    rerender(<EarnedTokens goods={goods} bonus={[]} label='Earned' />)
    expect(screen.getByRole('img', { name: 'Earned' })).toBeInTheDocument()
    expect(fresh()).toHaveLength(1)
    act(() => vi.advanceTimersByTime(1000))
    rerender(<EarnedTokens goods={goods} bonus={['?']} label='Earned' />)
    expect(fresh()).toHaveLength(1)
    expect(document.querySelector('[data-fresh]')).toHaveAttribute('data-kind', 'bonus')
  })

  it('stacks one edge per further token, capped, and slashes an empty pile', () => {
    expect(supplyLayers(0)).toBe(0)
    expect(supplyLayers(1)).toBe(0)
    expect(supplyLayers(3)).toBe(2)
    expect(supplyLayers(40)).toBe(SUPPLY_LAYERS)
    const { container, rerender } = render(<GoodsStackPile good='GOOD_TEA' values={[3, 2, 1]} />)
    expect(container.querySelectorAll('path')).toHaveLength(3)
    expect(container.querySelector('text')).toHaveTextContent('3')
    rerender(<GoodsStackPile good='GOOD_TEA' values={[]} />)
    expect(container.querySelector('svg')).toHaveAttribute('data-empty', 'true')
    expect(container.querySelector('text')).toBeNull()
    rerender(<BonusPile count={2} />)
    expect(container.querySelector('text')).toHaveTextContent('?')
    rerender(<BonusPile count={0} />)
    expect(container.querySelector('svg')).toHaveAttribute('data-empty', 'true')
    expect(container.querySelectorAll('path')).toHaveLength(2)
    expect(container.querySelector('text')).toBeNull()
  })

  it('draws the edges below the top piece, the deepest last in paint order', () => {
    const { container } = render(<GoodsStackPile good='GOOD_TEA' values={[3, 2, 1]} />)
    const offsets = [...container.querySelectorAll('g > path[transform]')].map(p =>
      Number(/translate\(0 ([\d.]+)\)/.exec(p.getAttribute('transform') ?? '')?.[1]),
    )
    expect(offsets).toHaveLength(2)
    expect(offsets[0]).toBeGreaterThan(offsets[1])
    expect(offsets[1]).toBeGreaterThan(0)
  })

  it('flips the yard control token only when it changes hands', () => {
    const { rerender } = render(<YardControlToken points={5} leader={null} />)
    const token = () => document.querySelector('[data-state]')
    expect(token()).toHaveAttribute('data-state', 'tied')
    expect(fresh()).toHaveLength(0)
    rerender(<YardControlToken points={5} leader='p1' />)
    expect(token()).toHaveAttribute('data-state', 'leading')
    expect(fresh()).toHaveLength(1)
    act(() => vi.advanceTimersByTime(1000))
    expect(fresh()).toHaveLength(0)
  })

  it('restarts the flip when the token changes hands again inside the window', () => {
    const { rerender } = render(<YardControlToken points={5} leader={null} />)
    rerender(<YardControlToken points={5} leader='p1' />)
    act(() => vi.advanceTimersByTime(600))
    rerender(<YardControlToken points={5} leader={null} />)
    expect(fresh()).toHaveLength(1)
    act(() => vi.advanceTimersByTime(600))
    expect(fresh()).toHaveLength(1)
    act(() => vi.advanceTimersByTime(400))
    expect(fresh()).toHaveLength(0)
  })

  it('skips the yard control flip when motion is reduced', () => {
    reduced.value = true
    const { rerender } = render(<YardControlToken points={5} leader={null} />)
    rerender(<YardControlToken points={5} leader='p1' />)
    expect(fresh()).toHaveLength(0)
  })
})
