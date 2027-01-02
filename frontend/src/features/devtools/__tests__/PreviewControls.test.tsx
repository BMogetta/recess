import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { pointer } from '@/test/pointer'
import {
  PREVIEW_CONTROLS_KEY,
  PREVIEW_CONTROLS_OPEN_KEY,
  PreviewControlRow,
  PreviewControls,
} from '../PreviewControls'

function setViewport(width: number, height: number) {
  for (const [prop, value] of [
    ['clientWidth', width],
    ['clientHeight', height],
  ] as const) {
    Object.defineProperty(document.documentElement, prop, { value, configurable: true })
  }
}

function renderControls() {
  return render(
    <PreviewControls>
      <PreviewControlRow label='Theme'>
        <button type='button'>Slate</button>
      </PreviewControlRow>
    </PreviewControls>,
  )
}

const toggle = () => screen.getByRole('button', { name: 'Preview controls' })

beforeEach(() => {
  localStorage.clear()
  setViewport(1000, 800)
})
afterEach(() => setViewport(0, 0))

describe('PreviewControls', () => {
  it('starts closed on the left edge and opens its panel beside the button', () => {
    renderControls()
    expect(toggle()).toHaveAttribute('aria-expanded', 'false')
    expect(toggle().style.left).toBe('8px')
    expect(toggle().style.top).toBe('380px')
    fireEvent.click(toggle())
    const panel = screen.getByRole('region', { name: 'Preview controls' })
    expect(toggle()).toHaveAttribute('aria-controls', panel.id)
    expect(screen.getByRole('button', { name: 'Slate' })).toBeInTheDocument()
    // Opens toward the larger half: below, from the button's left edge.
    expect(panel.style.left).toBe('8px')
    expect(panel.style.top).toBe('428px')
  })

  it('is dragged without toggling and reopens where it was left after a reload', () => {
    const first = renderControls()
    pointer('pointerDown', toggle(), 20, 400)
    pointer('pointerMove', toggle(), 900, 100)
    pointer('pointerUp', toggle(), 900, 100)
    fireEvent.click(toggle())
    expect(toggle()).toHaveAttribute('aria-expanded', 'false')
    expect(toggle().style.left).toBe('888px')
    expect(toggle().style.top).toBe('80px')
    fireEvent.click(toggle())
    expect(localStorage.getItem(PREVIEW_CONTROLS_OPEN_KEY)).toBe('true')
    first.unmount()

    renderControls()
    expect(toggle().style.left).toBe('888px')
    expect(toggle()).toHaveAttribute('aria-expanded', 'true')
    // Right half: the panel grows to the left of the button.
    const panel = screen.getByTestId('preview-controls')
    expect(Number.parseFloat(panel.style.left) + Number.parseFloat(panel.style.width)).toBe(928)
  })

  it('moves with the arrow keys and never leaves the viewport', () => {
    renderControls()
    fireEvent.keyDown(toggle(), { key: 'ArrowUp' })
    expect(toggle().style.top).toBe('364px')
    for (let i = 0; i < 5; i++) fireEvent.keyDown(toggle(), { key: 'ArrowLeft' })
    expect(toggle().style.left).toBe('0px')
    expect(JSON.parse(localStorage.getItem(PREVIEW_CONTROLS_KEY) ?? 'null')).toMatchObject({
      x: 0,
      y: 364,
    })
  })
})
