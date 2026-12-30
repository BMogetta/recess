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

  it('marks its root so the app shell can lock the page height', () => {
    render(<GameTable board={null} tid='my-game' />)
    const root = screen.getByTestId('my-game')
    expect(root).toHaveAttribute('data-game-viewport')
    expect(root).toHaveAttribute('data-game-table')
  })
})
