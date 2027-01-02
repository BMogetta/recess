import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { pointer } from '@/test/pointer'
import { FloatingResizeHandles } from '../FloatingResizeHandles'
import { useFloatingWindow } from '../useFloatingWindow'

const KEY = 'test:window'
const MIN = { width: 100, height: 80 }

function Harness({
  threshold = 0,
  onClick = () => {},
}: {
  threshold?: number
  onClick?: () => void
}) {
  const win = useFloatingWindow({
    storageKey: KEY,
    initial: vp => ({ x: vp.width - 250, y: 50, width: 200, height: 150 }),
    minSize: MIN,
    resizable: true,
    dragThreshold: threshold,
  })
  const { x, y, width, height } = win.rect
  return (
    <div data-testid='win' data-rect={`${x},${y},${width},${height}`}>
      <button
        type='button'
        {...win.handleProps}
        onClick={() => {
          if (!win.consumeDrag()) onClick()
        }}
      >
        handle
      </button>
      <FloatingResizeHandles window={win} />
    </div>
  )
}

function rectOf() {
  return screen.getByTestId('win').getAttribute('data-rect')
}

function setViewport(width: number, height: number) {
  Object.defineProperty(document.documentElement, 'clientWidth', {
    value: width,
    configurable: true,
  })
  Object.defineProperty(document.documentElement, 'clientHeight', {
    value: height,
    configurable: true,
  })
}

beforeEach(() => {
  localStorage.clear()
  setViewport(1000, 800)
})

afterEach(() => {
  setViewport(0, 0)
})

describe('useFloatingWindow', () => {
  it('starts at the initial rect for the viewport', () => {
    render(<Harness />)
    expect(rectOf()).toBe('750,50,200,150')
  })

  it('drags with the pointer, stays inside the viewport and keeps the rect', () => {
    const first = render(<Harness />)
    const handle = screen.getByRole('button', { name: 'handle' })
    pointer('pointerDown', handle, 800, 60)
    pointer('pointerMove', handle, 700, 100)
    expect(rectOf()).toBe('650,90,200,150')
    pointer('pointerMove', handle, 5000, 5000)
    expect(rectOf()).toBe('800,650,200,150')
    pointer('pointerUp', handle, 5000, 5000)
    expect(JSON.parse(localStorage.getItem(KEY) ?? 'null')).toEqual({
      x: 800,
      y: 650,
      width: 200,
      height: 150,
    })
    first.unmount()
    render(<Harness />)
    expect(rectOf()).toBe('800,650,200,150')
  })

  it('keeps a click below the drag threshold and drops the click that ends a drag', () => {
    const onClick = vi.fn()
    render(<Harness threshold={5} onClick={onClick} />)
    const handle = screen.getByRole('button', { name: 'handle' })
    pointer('pointerDown', handle, 800, 60)
    pointer('pointerMove', handle, 802, 61)
    pointer('pointerUp', handle, 802, 61)
    fireEvent.click(handle)
    expect(onClick).toHaveBeenCalledTimes(1)
    expect(rectOf()).toBe('750,50,200,150')

    pointer('pointerDown', handle, 800, 60)
    pointer('pointerMove', handle, 760, 60)
    pointer('pointerUp', handle, 760, 60)
    fireEvent.click(handle)
    expect(onClick).toHaveBeenCalledTimes(1)
    expect(rectOf()).toBe('710,50,200,150')
  })

  it('moves with the arrow keys and resizes with Shift + arrows', () => {
    render(<Harness />)
    const handle = screen.getByRole('button', { name: 'handle' })
    fireEvent.keyDown(handle, { key: 'ArrowLeft' })
    fireEvent.keyDown(handle, { key: 'ArrowDown' })
    expect(rectOf()).toBe('734,66,200,150')
    fireEvent.keyDown(handle, { key: 'ArrowRight', shiftKey: true })
    fireEvent.keyDown(handle, { key: 'ArrowUp', shiftKey: true })
    expect(rectOf()).toBe('734,66,216,134')
    // Other keys and modified arrows are left alone.
    fireEvent.keyDown(handle, { key: 'ArrowLeft', ctrlKey: true })
    fireEvent.keyDown(handle, { key: 'Enter' })
    expect(rectOf()).toBe('734,66,216,134')
    expect(JSON.parse(localStorage.getItem(KEY) ?? 'null')).toEqual({
      x: 734,
      y: 66,
      width: 216,
      height: 134,
    })
  })

  it('resizes from the corner grip down to the minimum size', () => {
    const { container } = render(<Harness />)
    const corner = container.querySelector('[data-edge="se"]') as HTMLElement
    pointer('pointerDown', corner, 950, 200)
    pointer('pointerMove', corner, 990, 260)
    expect(rectOf()).toBe('750,50,240,210')
    pointer('pointerMove', corner, 0, 0)
    expect(rectOf()).toBe('750,50,100,80')
    pointer('pointerUp', corner, 0, 0)
    const right = container.querySelector('[data-edge="e"]') as HTMLElement
    pointer('pointerDown', right, 850, 100)
    pointer('pointerMove', right, 900, 300)
    pointer('pointerUp', right, 900, 300)
    expect(rectOf()).toBe('750,50,150,80')
  })

  it('moves back inside when the browser window shrinks, and clamps a stored rect', () => {
    localStorage.setItem(KEY, JSON.stringify({ x: 5000, y: 5000, width: 300, height: 200 }))
    render(<Harness />)
    expect(rectOf()).toBe('700,600,300,200')
    setViewport(500, 400)
    fireEvent(window, new Event('resize'))
    expect(rectOf()).toBe('200,200,300,200')
  })

  it('ignores a stored value that is not a rect', () => {
    localStorage.setItem(KEY, JSON.stringify({ x: 'a' }))
    render(<Harness />)
    expect(rectOf()).toBe('750,50,200,150')
  })
})
