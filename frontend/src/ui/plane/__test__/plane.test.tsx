import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { PlaneProbes, readPlane } from '../plane'
import { type Tilt, tiltQuad } from '../planeMath'

const SIZE = { width: 800, height: 500 }
const TILT: Tilt = { angle: 18, perspective: 1500, origin: { x: 400, y: 500 } }

function renderPlane(transform: string) {
  render(
    <div data-table-plane='' style={{ transform }} data-testid='plane'>
      <PlaneProbes />
      <button type='button'>on the plane</button>
    </div>,
  )
  const plane = screen.getByTestId('plane')
  vi.spyOn(plane, 'clientWidth', 'get').mockReturnValue(SIZE.width)
  vi.spyOn(plane, 'clientHeight', 'get').mockReturnValue(SIZE.height)
  // jsdom has no layout: report the corners a browser would project.
  const quad = tiltQuad(TILT, SIZE, { x: 20, y: 30 })
  plane.querySelectorAll<HTMLElement>('[data-plane-probe]').forEach((probe, i) => {
    vi.spyOn(probe, 'getBoundingClientRect').mockReturnValue(
      new DOMRect(quad[i].x, quad[i].y, 0, 0),
    )
  })
  return screen.getByRole('button')
}

afterEach(() => {
  vi.restoreAllMocks()
})

describe('readPlane', () => {
  it('maps through the probes of a transformed plane', () => {
    const inner = renderPlane('rotateX(18deg)')
    const plane = readPlane(inner)
    expect(plane).not.toBeNull()
    const p = plane?.toScreen({ x: 400, y: 250 })
    const back = plane?.toLocal(p ?? { x: 0, y: 0 })
    expect(back?.x).toBeCloseTo(400, 6)
    expect(back?.y).toBeCloseTo(250, 6)
  })

  it('is null on a flat table and off the table', () => {
    expect(readPlane(renderPlane('none'))).toBeNull()
    expect(readPlane(document.body)).toBeNull()
    expect(readPlane(null)).toBeNull()
  })
})
