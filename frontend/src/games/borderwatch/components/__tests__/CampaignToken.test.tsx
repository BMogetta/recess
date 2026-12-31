import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { PostTrack, TokenTally } from '../CampaignToken'

const reduced = vi.hoisted(() => ({ value: false }))
vi.mock('@/hooks/useMotionPreference', () => ({
  useReducedMotionPreference: () => reduced.value,
}))

const fresh = () => document.querySelectorAll('[data-fresh]')

describe('PostTrack', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    reduced.value = false
  })
  afterEach(() => vi.useRealTimers())

  it('names the row once and draws secured posts, then open slots', () => {
    render(<PostTrack count={2} total={5} side='opp' label='Posts secured: 2 of 5' tid='t' />)
    expect(screen.getByRole('img', { name: 'Posts secured: 2 of 5' })).toHaveTextContent('2/5')
    expect(document.querySelectorAll('[data-kind="post-opp"]')).toHaveLength(2)
    expect(document.querySelectorAll('[data-kind="post-open-opp"]')).toHaveLength(3)
  })

  it('draws every post once a seat passes the target', () => {
    render(<PostTrack count={6} total={5} side='self' label='x' tid='t' />)
    expect(document.querySelectorAll('[data-kind="post-self"]')).toHaveLength(6)
    expect(document.querySelectorAll('[data-kind="post-open-self"]')).toHaveLength(0)
  })

  it('raises only the posts secured after mount, then settles', () => {
    const { rerender } = render(<PostTrack count={1} total={5} side='self' label='x' tid='t' />)
    expect(fresh()).toHaveLength(0)
    rerender(<PostTrack count={2} total={5} side='self' label='x' tid='t' />)
    expect(fresh()).toHaveLength(1)
    act(() => vi.advanceTimersByTime(1000))
    expect(fresh()).toHaveLength(0)
  })

  it('skips the flourish when motion is reduced', () => {
    reduced.value = true
    const { rerender } = render(<PostTrack count={1} total={5} side='self' label='x' tid='t' />)
    rerender(<PostTrack count={2} total={5} side='self' label='x' tid='t' />)
    expect(fresh()).toHaveLength(0)
  })
})

describe('TokenTally', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    reduced.value = false
  })
  afterEach(() => vi.useRealTimers())

  it('names the tally with its count and marks zero as empty', () => {
    const { rerender } = render(
      <TokenTally kind='order-broken' count={0} label='Orders played: 0' tid='t' />,
    )
    const row = screen.getByRole('img', { name: 'Orders played: 0' })
    expect(row).toHaveAttribute('data-empty')
    rerender(<TokenTally kind='order-broken' count={2} label='Orders played: 2' tid='t' />)
    expect(screen.getByRole('img', { name: 'Orders played: 2' })).not.toHaveAttribute('data-empty')
    expect(fresh()).toHaveLength(1)
    act(() => vi.advanceTimersByTime(1000))
    expect(fresh()).toHaveLength(0)
  })

  it('does not bump on a drop', () => {
    const { rerender } = render(<TokenTally kind='order-sealed' count={2} label='x' tid='t' />)
    rerender(<TokenTally kind='order-sealed' count={1} label='x' tid='t' />)
    expect(fresh()).toHaveLength(0)
  })
})
