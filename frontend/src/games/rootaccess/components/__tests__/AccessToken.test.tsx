import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AccessTokenTrack } from '../AccessToken'

const reduced = vi.hoisted(() => ({ value: false }))
vi.mock('@/hooks/useMotionPreference', () => ({
  useReducedMotionPreference: () => reduced.value,
}))

const fresh = () => document.querySelectorAll('[data-fresh]')

describe('AccessTokenTrack', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    reduced.value = false
  })
  afterEach(() => vi.useRealTimers())

  it('names the count once and hides the track without a label', () => {
    const { rerender } = render(
      <AccessTokenTrack count={2} total={5} label='Access Tokens: 2 of 5' />,
    )
    expect(screen.getByRole('img', { name: 'Access Tokens: 2 of 5' })).toBeInTheDocument()
    rerender(<AccessTokenTrack count={2} total={5} />)
    expect(screen.queryByRole('img')).not.toBeInTheDocument()
    expect(document.querySelectorAll('[data-state="earned"]')).toHaveLength(2)
    expect(document.querySelectorAll('[data-state="locked"]')).toHaveLength(3)
  })

  it('plays the unlock only on tokens gained after mount, then settles', () => {
    const { rerender } = render(<AccessTokenTrack count={1} total={5} />)
    expect(fresh()).toHaveLength(0)
    rerender(<AccessTokenTrack count={3} total={5} />)
    expect(fresh()).toHaveLength(2)
    act(() => vi.advanceTimersByTime(1000))
    expect(fresh()).toHaveLength(0)
  })

  it('skips the unlock when motion is reduced', () => {
    reduced.value = true
    const { rerender } = render(<AccessTokenTrack count={0} total={5} />)
    rerender(<AccessTokenTrack count={1} total={5} />)
    expect(fresh()).toHaveLength(0)
  })

  it('resets without a flourish when the count drops, then animates the next gain', () => {
    const { rerender } = render(<AccessTokenTrack count={4} total={5} />)
    rerender(<AccessTokenTrack count={0} total={5} />)
    expect(fresh()).toHaveLength(0)
    rerender(<AccessTokenTrack count={1} total={5} />)
    expect(fresh()).toHaveLength(1)
  })

  it('keeps every token gained inside the window fresh until it settles', () => {
    const { rerender } = render(<AccessTokenTrack count={1} total={5} />)
    rerender(<AccessTokenTrack count={2} total={5} />)
    act(() => vi.advanceTimersByTime(500))
    rerender(<AccessTokenTrack count={3} total={5} />)
    expect(fresh()).toHaveLength(2)
    act(() => vi.advanceTimersByTime(1000))
    expect(fresh()).toHaveLength(0)
  })
})
