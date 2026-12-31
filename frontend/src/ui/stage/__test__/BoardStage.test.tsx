import { HotkeyManager, HotkeysProvider } from '@tanstack/react-hotkeys'
import { act, createEvent, fireEvent, render, screen } from '@testing-library/react'
import { createRef } from 'react'
import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import { BoardStage, type BoardStageHandle } from '../BoardStage'
import { STAGE_HOTKEYS } from '../shortcuts'

// jsdom has no layout: give the stage viewport and its content sizes so the
// fit math has something to work with (viewport 800x400, content 1000x500,
// so the fit scale is 0.8).
const SIZES: Record<string, { w: number; h: number }> = {
  'st-viewport': { w: 800, h: 400 },
  'st-content': { w: 1000, h: 500 },
}

function sizeOf(el: HTMLElement) {
  return SIZES[el.getAttribute('data-testid') ?? '']
}

const originals = {
  clientWidth: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'clientWidth'),
  clientHeight: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'clientHeight'),
  offsetWidth: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetWidth'),
  offsetHeight: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetHeight'),
}

beforeAll(() => {
  Object.defineProperty(HTMLElement.prototype, 'clientWidth', {
    configurable: true,
    get(this: HTMLElement) {
      return sizeOf(this)?.w ?? 0
    },
  })
  Object.defineProperty(HTMLElement.prototype, 'clientHeight', {
    configurable: true,
    get(this: HTMLElement) {
      return sizeOf(this)?.h ?? 0
    },
  })
  Object.defineProperty(HTMLElement.prototype, 'offsetWidth', {
    configurable: true,
    get(this: HTMLElement) {
      return sizeOf(this)?.w ?? 0
    },
  })
  Object.defineProperty(HTMLElement.prototype, 'offsetHeight', {
    configurable: true,
    get(this: HTMLElement) {
      return sizeOf(this)?.h ?? 0
    },
  })
})

afterAll(() => {
  for (const [key, desc] of Object.entries(originals)) {
    if (desc) Object.defineProperty(HTMLElement.prototype, key, desc)
  }
})

function renderStage(onClick = vi.fn()) {
  const ref = createRef<BoardStageHandle>()
  render(
    <BoardStage ref={ref} label='Board' tid='st'>
      <button type='button' onClick={onClick}>
        Post 1
      </button>
    </BoardStage>,
  )
  return { ref, onClick, viewport: screen.getByTestId('st-viewport') }
}

function zoomOf(viewport: HTMLElement) {
  return Number(viewport.getAttribute('data-zoom'))
}

function pointer(
  type: 'pointerDown' | 'pointerMove' | 'pointerUp' | 'pointerCancel',
  el: Element,
  x: number,
  y: number,
  opts: { id?: number; kind?: string; buttons?: number } = {},
) {
  const event = createEvent[type](el, { pointerId: opts.id ?? 1, button: 0, isPrimary: true })
  // jsdom's PointerEvent does not take coordinates or a pointer type from init.
  Object.defineProperties(event, {
    clientX: { value: x },
    clientY: { value: y },
    pointerId: { value: opts.id ?? 1 },
    pointerType: { value: opts.kind ?? 'mouse' },
    buttons: { value: opts.buttons ?? (type === 'pointerUp' ? 0 : 1) },
  })
  fireEvent(el, event)
}

describe('BoardStage', () => {
  it('fits the content and names the stage and its controls', () => {
    const { viewport } = renderStage()
    expect(screen.getByRole('group', { name: 'Board' })).toBe(viewport)
    expect(screen.getByTestId('st-content').style.transform).toContain('scale(0.8)')
    expect(zoomOf(viewport)).toBe(1)
    expect(screen.getByRole('button', { name: 'Zoom out' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Show the whole board' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Zoom in' })).toBeEnabled()
  })

  it('places the zoom controls in the top-left corner by default', () => {
    renderStage()
    expect(screen.getByRole('group', { name: 'Board zoom' })).toHaveAttribute(
      'data-placement',
      'top-start',
    )
  })

  it('zooms with the controls and returns to fit', () => {
    const { viewport } = renderStage()
    fireEvent.click(screen.getByRole('button', { name: 'Zoom in' }))
    expect(zoomOf(viewport)).toBeCloseTo(1.25)
    expect(viewport).toHaveAttribute('data-pannable')
    fireEvent.click(screen.getByRole('button', { name: 'Show the whole board' }))
    expect(zoomOf(viewport)).toBe(1)
    expect(viewport).not.toHaveAttribute('data-pannable')
  })

  it('zooms and pans with the keyboard', () => {
    const { viewport } = renderStage()
    viewport.focus()
    fireEvent.keyDown(viewport, { key: '+' })
    fireEvent.keyDown(viewport, { key: '+' })
    expect(zoomOf(viewport)).toBeCloseTo(1.5625)
    const before = screen.getByTestId('st-content').style.transform
    fireEvent.keyDown(viewport, { key: 'ArrowLeft' })
    expect(screen.getByTestId('st-content').style.transform).not.toBe(before)
    fireEvent.keyDown(viewport, { key: '-' })
    expect(zoomOf(viewport)).toBeCloseTo(1.25)
    fireEvent.keyDown(viewport, { key: '0' })
    expect(zoomOf(viewport)).toBe(1)
  })

  it('zooms with the keys the player bound, and only while the board has focus', () => {
    render(
      <HotkeysProvider appHotkeys={STAGE_HOTKEYS} customHotkeys={{ 'stage.zoomIn': 'I' }}>
        <button type='button'>Outside</button>
        <BoardStage label='Board' tid='st'>
          <span>Post 1</span>
        </BoardStage>
      </HotkeysProvider>,
    )
    const viewport = screen.getByTestId('st-viewport')
    screen.getByRole('button', { name: 'Outside' }).focus()
    fireEvent.keyDown(document.activeElement ?? document.body, { key: 'i' })
    expect(zoomOf(viewport)).toBe(1)
    viewport.focus()
    fireEvent.keyDown(viewport, { key: '+' })
    expect(zoomOf(viewport)).toBe(1)
    fireEvent.keyDown(viewport, { key: 'i' })
    expect(zoomOf(viewport)).toBeCloseTo(1.25)
    HotkeyManager.resetInstance()
  })

  it('does not pan at fit, and clicks on the board go through', () => {
    const { viewport, onClick } = renderStage()
    const button = screen.getByRole('button', { name: 'Post 1' })
    const before = screen.getByTestId('st-content').style.transform
    pointer('pointerDown', button, 100, 100)
    pointer('pointerMove', button, 200, 150)
    pointer('pointerUp', button, 200, 150)
    fireEvent.click(button)
    expect(screen.getByTestId('st-content').style.transform).toBe(before)
    expect(onClick).toHaveBeenCalledTimes(1)
    expect(viewport).not.toHaveAttribute('data-panning')
  })

  it('pans by dragging when zoomed in and swallows the click that ends the drag', () => {
    const { viewport, onClick } = renderStage()
    fireEvent.click(screen.getByRole('button', { name: 'Zoom in' }))
    const button = screen.getByRole('button', { name: 'Post 1' })
    const before = screen.getByTestId('st-content').style.transform
    pointer('pointerDown', button, 300, 200)
    pointer('pointerMove', button, 302, 201)
    expect(viewport).not.toHaveAttribute('data-panning')
    pointer('pointerMove', button, 260, 180)
    expect(viewport).toHaveAttribute('data-panning')
    pointer('pointerUp', button, 260, 180)
    fireEvent.click(button)
    expect(screen.getByTestId('st-content').style.transform).not.toBe(before)
    expect(onClick).not.toHaveBeenCalled()
    // The next, separate click works again.
    fireEvent.click(button)
    expect(onClick).toHaveBeenCalledTimes(1)
  })

  it('pinches with two fingers and keeps panning with the one left', () => {
    const { viewport } = renderStage()
    const touch = { kind: 'touch' }
    pointer('pointerDown', viewport, 300, 200, { ...touch, id: 1 })
    pointer('pointerDown', viewport, 400, 200, { ...touch, id: 2 })
    pointer('pointerMove', viewport, 450, 200, { ...touch, id: 2 })
    expect(zoomOf(viewport)).toBeCloseTo(1.5)
    pointer('pointerUp', viewport, 450, 200, { ...touch, id: 2 })
    const before = screen.getByTestId('st-content').style.transform
    pointer('pointerMove', viewport, 260, 180, { ...touch, id: 1 })
    expect(screen.getByTestId('st-content').style.transform).not.toBe(before)
    pointer('pointerCancel', viewport, 260, 180, { ...touch, id: 1 })
    expect(viewport).not.toHaveAttribute('data-panning')
  })

  it('counts zooming back out to the minimum as the fit view', () => {
    const { viewport } = renderStage()
    fireEvent.click(screen.getByRole('button', { name: 'Zoom in' }))
    fireEvent.click(screen.getByRole('button', { name: 'Zoom out' }))
    expect(zoomOf(viewport)).toBe(1)
    expect(screen.getByRole('button', { name: 'Show the whole board' })).toBeDisabled()
  })

  it('drops a mouse press released outside the stage', () => {
    const { viewport, onClick } = renderStage()
    fireEvent.click(screen.getByRole('button', { name: 'Zoom in' }))
    const button = screen.getByRole('button', { name: 'Post 1' })
    pointer('pointerDown', button, 300, 200)
    // Comes back with no button held: no pan, and the next click works.
    pointer('pointerMove', button, 200, 100, { buttons: 0 })
    expect(viewport).not.toHaveAttribute('data-panning')
    fireEvent.click(button)
    expect(onClick).toHaveBeenCalledTimes(1)
  })

  it('zooms around the cursor with ctrl + wheel', () => {
    const { viewport } = renderStage()
    fireEvent.wheel(viewport, { deltaY: -50, ctrlKey: true, clientX: 400, clientY: 200 })
    expect(zoomOf(viewport)).toBeGreaterThan(1)
  })

  it('exposes an imperative API', () => {
    const { ref, viewport } = renderStage()
    act(() => ref.current?.zoomTo(2))
    expect(zoomOf(viewport)).toBeCloseTo(2)
    expect(ref.current?.getView()).toMatchObject({
      pannable: true,
      fitted: false,
      canZoomOut: true,
    })
    act(() => ref.current?.fit())
    expect(ref.current?.getView()).toMatchObject({ zoom: 1, fitted: true, canZoomOut: false })
  })
})
