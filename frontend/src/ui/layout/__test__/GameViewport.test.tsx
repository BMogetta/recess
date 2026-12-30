import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { GameViewport } from '../GameViewport'

describe('GameViewport', () => {
  it('renders only the regions it is given', () => {
    render(<GameViewport board={<p>board</p>} hand={<p>hand</p>} />)
    expect(screen.getByTestId('gv-board')).toHaveTextContent('board')
    expect(screen.getByTestId('gv-hand')).toHaveTextContent('hand')
    expect(screen.queryByTestId('gv-opponents')).not.toBeInTheDocument()
    expect(screen.queryByTestId('gv-side')).not.toBeInTheDocument()
    expect(screen.queryByTestId('gv-side-toggle')).not.toBeInTheDocument()
  })

  it('marks its root so the app shell can lock the page height', () => {
    render(<GameViewport board={null} tid='my-game' />)
    expect(screen.getByTestId('my-game')).toHaveAttribute('data-game-viewport')
  })

  it('names the side panel and wires its toggle', () => {
    render(<GameViewport board={null} side={<p>log</p>} sideLabel='Details' />)
    const panel = screen.getByRole('region', { name: 'Details' })
    const toggle = screen.getByRole('button', { name: 'Details' })
    expect(toggle).toHaveAttribute('aria-controls', panel.id)
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(toggle)
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
  })
})
