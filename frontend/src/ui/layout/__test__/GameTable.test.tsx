import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { GameTable } from '../GameTable'

describe('GameTable', () => {
  it('renders only the regions it is given, with the fit-check test ids', () => {
    render(<GameTable board={<p>board</p>} bottom={<p>hand</p>} />)
    expect(screen.getByTestId('gv-board')).toHaveTextContent('board')
    expect(screen.getByTestId('gv-hand')).toHaveTextContent('hand')
    expect(screen.queryByTestId('gv-opponents')).not.toBeInTheDocument()
    expect(screen.queryByTestId('gt-objects')).not.toBeInTheDocument()
  })

  it('places objects on the felt and the overlay inside the board cell', () => {
    render(
      <GameTable
        board={<p>board</p>}
        top={<p>opponent</p>}
        objects={<p>deck</p>}
        overlay={<p>status</p>}
      />,
    )
    expect(screen.getByTestId('gv-opponents')).toHaveTextContent('opponent')
    expect(screen.getByTestId('gt-objects')).toHaveTextContent('deck')
    expect(screen.getByTestId('gv-board')).toHaveTextContent('status')
  })

  it('puts the far seat and the felt on one plane, with the own seat outside it', () => {
    render(<GameTable board={<p>board</p>} top={<p>opponent</p>} bottom={<p>hand</p>} />)
    const plane = screen.getByTestId('gv-board').closest('[data-table-plane]')
    expect(plane).not.toBeNull()
    expect(plane?.contains(screen.getByTestId('gv-opponents'))).toBe(true)
    expect(plane?.contains(screen.getByTestId('gv-hand'))).toBe(false)
    expect(plane?.querySelectorAll(':scope > [data-plane-probe]')).toHaveLength(4)
  })

  it('marks its root so the app shell can lock the page height', () => {
    render(<GameTable board={null} tid='my-game' />)
    const root = screen.getByTestId('my-game')
    expect(root).toHaveAttribute('data-game-table')
  })

  it('lays a game material on the felt, and plain felt without one', () => {
    const { rerender } = render(<GameTable board={null} />)
    expect(screen.getByTestId('gt-felt')).not.toHaveAttribute('data-material')
    rerender(<GameTable board={null} material={{ id: 'map', className: 'mapMaterial' }} />)
    const felt = screen.getByTestId('gt-felt')
    expect(felt).toHaveAttribute('data-material', 'map')
    expect(felt).toHaveClass('mapMaterial')
  })

  it('drops the material for the plain felt table style and for high contrast', () => {
    // jsdom does not apply CSS modules, so check the rule itself: both
    // attributes reset every material variable on the felt.
    const css = readFileSync(resolve(__dirname, '../GameTable.module.css'), 'utf8')
    const rule = css.match(
      /:global\(:root\[data-table-style="felt"\]\) \.felt,\s*:global\(:root\[data-contrast="high"\]\) \.felt \{([^}]*)\}/,
    )
    expect(rule).not.toBeNull()
    for (const name of [
      '--gt-material-base',
      '--gt-material-layers',
      '--gt-material-light',
      '--gt-material-edge',
    ]) {
      expect(rule?.[1]).toContain(`${name}: initial;`)
    }
  })
})
