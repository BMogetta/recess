import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { GOODS } from '../types'
import { EarnedTokens, GOODS_TOKEN_SHAPES, SealTrack } from '../YardToken'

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
})
