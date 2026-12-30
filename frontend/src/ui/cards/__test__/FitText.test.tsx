import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { FitText } from '../FitText'

// jsdom has no layout. These tests fake one: the box is 100x20 and its text
// is 300x18 at full size, so it fits at a third of its size or less.
function fakeLayout({ textWidth = 300, textHeight = 18, box = [100, 20] } = {}) {
  const scaleOf = (el: HTMLElement) => {
    const inner = el.firstElementChild as HTMLElement | null
    return Number(inner?.style.getPropertyValue('--fit-scale') || 1)
  }
  const isBox = (el: HTMLElement) => el.hasAttribute('data-fit-text')
  const spies = [
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(function (
      this: HTMLElement,
    ) {
      return isBox(this) ? box[0] : 0
    }),
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockImplementation(function (
      this: HTMLElement,
    ) {
      return isBox(this) ? box[1] : 0
    }),
    vi.spyOn(HTMLElement.prototype, 'scrollWidth', 'get').mockImplementation(function (
      this: HTMLElement,
    ) {
      return isBox(this) ? Math.max(box[0], Math.ceil(textWidth * scaleOf(this))) : 0
    }),
    vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockImplementation(function (
      this: HTMLElement,
    ) {
      return isBox(this) ? Math.max(box[1], Math.ceil(textHeight * scaleOf(this))) : 0
    }),
  ]
  return () => {
    for (const s of spies) s.mockRestore()
  }
}

let restore: (() => void) | undefined
afterEach(() => restore?.())

describe('FitText', () => {
  it('renders its text whole, in a marked box', () => {
    render(<FitText className='name'>Informe de explorador</FitText>)
    const box = screen.getByText('Informe de explorador').parentElement as HTMLElement
    expect(box).toHaveAttribute('data-fit-text')
    expect(box.className).toContain('name')
    expect(box.textContent).toBe('Informe de explorador')
  })

  it('does nothing without layout (jsdom, display: none)', () => {
    render(<FitText>Text</FitText>)
    const inner = screen.getByText('Text')
    expect(inner.style.getPropertyValue('--fit-scale')).toBe('')
  })

  it('shrinks text that overflows until it fits', () => {
    restore = fakeLayout()
    render(<FitText style={{ fontSize: '20px' }}>Long text</FitText>)
    const inner = screen.getByText('Long text')
    const scale = Number(inner.style.getPropertyValue('--fit-scale'))
    expect(scale).toBeLessThanOrEqual(1 / 3)
    expect(scale).toBeGreaterThan(0.32)
    expect(inner.parentElement?.dataset.fit).toBe('fit')
  })

  it('keeps the full size when the text fits', () => {
    restore = fakeLayout({ textWidth: 80 })
    render(<FitText style={{ fontSize: '20px' }}>Short</FitText>)
    expect(screen.getByText('Short').style.getPropertyValue('--fit-scale')).toBe('1')
  })

  it('reports an overflow it cannot fix at the minimum size', () => {
    // Text that never fits: wider than the box at any scale above the floor.
    restore = fakeLayout({ textWidth: 100_000 })
    render(
      <FitText minPx={4} style={{ fontSize: '20px' }}>
        Huge
      </FitText>,
    )
    expect(screen.getByText('Huge').parentElement?.dataset.fit).toBe('overflow')
  })
})
