import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Coin } from '../Coin'
import { DiceTray } from '../DiceTray'
import { Die } from '../Die'
import type { DieSides } from '../types'
import { FADE_MS, LAND_MS } from '../useRoll'

const reduced = vi.hoisted(() => ({ value: false }))
vi.mock('motion/react', async importOriginal => {
  const actual = await importOriginal<typeof import('motion/react')>()
  return { ...actual, useReducedMotion: () => reduced.value }
})

beforeEach(() => {
  vi.useFakeTimers()
  reduced.value = false
})
afterEach(() => {
  vi.useRealTimers()
})

function face(el: HTMLElement): string {
  return el.querySelector('[data-face]')?.textContent ?? ''
}

function advance(ms: number) {
  act(() => {
    vi.advanceTimersByTime(ms)
  })
}

const ALL: DieSides[] = [4, 6, 8, 10, 12, 20]

describe('Die', () => {
  it.each(ALL)('d%i lands on the value it was given', sides => {
    const onSettled = vi.fn()
    const { rerender } = render(<Die sides={sides} value={1} rollKey={0} />)
    rerender(<Die sides={sides} value={sides} rollKey={1} onSettled={onSettled} />)
    const die = screen.getByRole('img', { name: `d${sides}, rolling` })
    expect(die).toHaveAttribute('data-phase', 'landing')
    advance(LAND_MS + 10)
    expect(die).toHaveAttribute('data-phase', 'settled')
    expect(die).toHaveAttribute('data-value', String(sides))
    expect(face(die)).toBe(String(sides))
    expect(die).toHaveAccessibleName(`d${sides} showing ${sides}`)
    expect(onSettled).toHaveBeenCalledWith(sides)
  })

  it('replays when the key changes even if the value repeats', () => {
    const onSettled = vi.fn()
    const { rerender } = render(<Die sides={20} value={17} rollKey={0} onSettled={onSettled} />)
    rerender(<Die sides={20} value={17} rollKey={1} onSettled={onSettled} />)
    advance(LAND_MS + 10)
    rerender(<Die sides={20} value={17} rollKey={2} onSettled={onSettled} />)
    expect(screen.getByRole('img')).toHaveAttribute('data-phase', 'landing')
    advance(LAND_MS + 10)
    expect(onSettled).toHaveBeenCalledTimes(2)
    expect(face(screen.getByRole('img'))).toBe('17')
  })

  it('tumbles while the value is pending and lands on the late value', () => {
    const { rerender } = render(<Die sides={12} value={3} rollKey={0} />)
    rerender(<Die sides={12} value={null} rollKey={1} />)
    advance(5000)
    const die = screen.getByRole('img')
    expect(die).toHaveAttribute('data-phase', 'tumbling')
    rerender(<Die sides={12} value={11} rollKey={1} />)
    expect(die).toHaveAttribute('data-phase', 'landing')
    advance(LAND_MS + 10)
    expect(die).toHaveAttribute('data-value', '11')
  })

  it('shows the result with a short fade under reduced motion', () => {
    reduced.value = true
    const { rerender } = render(<Die sides={8} value={2} rollKey={0} />)
    rerender(<Die sides={8} value={7} rollKey={1} />)
    const die = screen.getByRole('img')
    expect(die).toHaveAttribute('data-phase', 'fade')
    advance(FADE_MS + 10)
    expect(die).toHaveAttribute('data-value', '7')
  })

  it('announces the result once it settles', () => {
    const { rerender, container } = render(<Die sides={20} value={1} rollKey={0} />)
    const live = () => container.querySelector('[aria-live]')
    expect(live()).toHaveTextContent('')
    rerender(<Die sides={20} value={17} rollKey={1} />)
    expect(live()).toHaveTextContent('')
    advance(LAND_MS + 10)
    expect(live()).toHaveTextContent('d20 rolled 17')
  })
})

describe('Coin', () => {
  it.each(['heads', 'tails'] as const)('lands on %s and announces it', result => {
    const { rerender, container } = render(<Coin result='heads' rollKey={0} />)
    rerender(<Coin result={result} rollKey={1} />)
    advance(LAND_MS + 10)
    const coin = screen.getByRole('img')
    expect(coin).toHaveAttribute('data-value', result)
    expect(coin).toHaveAccessibleName(`Coin showing ${result}`)
    expect(container.querySelector('[aria-live]')).toHaveTextContent(`Coin: ${result}`)
  })
})

describe('DiceTray', () => {
  it('rolls with staggered timing and announces the combined result once', () => {
    const onSettled = vi.fn()
    const items = (v: number | null) =>
      [
        { id: 'a', kind: 'die', sides: 6, value: v },
        { id: 'b', kind: 'die', sides: 20, value: v === null ? null : 17 },
        { id: 'c', kind: 'coin', result: v === null ? null : 'tails' },
      ] as const
    const { rerender, container } = render(<DiceTray items={[...items(2)]} rollKey={0} />)
    rerender(
      <DiceTray items={[...items(null)]} rollKey={1} staggerMs={100} onSettled={onSettled} />,
    )
    advance(3000)
    expect(onSettled).not.toHaveBeenCalled()
    rerender(<DiceTray items={[...items(4)]} rollKey={1} staggerMs={100} onSettled={onSettled} />)
    // The first die settles before the last one (stagger).
    advance(LAND_MS + 10)
    expect(screen.getAllByRole('img')[0]).toHaveAttribute('data-phase', 'settled')
    expect(screen.getAllByRole('img')[2]).toHaveAttribute('data-phase', 'landing')
    advance(300)
    expect(onSettled).toHaveBeenCalledTimes(1)
    const live = container.querySelector(
      ':scope > div > [aria-live], [data-testid="dice-tray"] > [aria-live]',
    )
    expect(live).toHaveTextContent('Rolled d6 4, d20 17, coin tails')
  })
})
