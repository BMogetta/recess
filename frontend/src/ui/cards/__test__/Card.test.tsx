import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { Card } from '../Card'

describe('Card', () => {
  it('renders front face content', () => {
    render(<Card front={<span>Ace</span>} />)
    expect(screen.getByText('Ace')).toBeInTheDocument()
  })

  it('renders custom back face content', () => {
    render(<Card front={<span>Ace</span>} back={<span>Custom back</span>} />)
    expect(screen.getByText('Custom back')).toBeInTheDocument()
  })

  it('renders default back pattern when no back prop', () => {
    const { container } = render(<Card front={<span>Ace</span>} />)
    expect(container.querySelector('[class*="defaultBack"]')).toBeInTheDocument()
  })

  it('calls onClick when clicked', () => {
    const onClick = vi.fn()
    render(<Card front={<span>Ace</span>} onClick={onClick} />)
    fireEvent.click(screen.getByTestId('card'))
    expect(onClick).toHaveBeenCalledOnce()
  })

  it('calls onFlip with toggled value when clicked', () => {
    const onFlip = vi.fn()
    render(<Card front={<span>Ace</span>} faceDown={true} onFlip={onFlip} />)
    fireEvent.click(screen.getByTestId('card'))
    expect(onFlip).toHaveBeenCalledWith(false)
  })

  it('calls onFlip(true) when face-up card is clicked', () => {
    const onFlip = vi.fn()
    render(<Card front={<span>Ace</span>} faceDown={false} onFlip={onFlip} />)
    fireEvent.click(screen.getByTestId('card'))
    expect(onFlip).toHaveBeenCalledWith(true)
  })

  it('does not fire callbacks when disabled', () => {
    const onClick = vi.fn()
    const onFlip = vi.fn()
    render(<Card front={<span>Ace</span>} disabled={true} onClick={onClick} onFlip={onFlip} />)
    fireEvent.click(screen.getByTestId('card'))
    expect(onClick).not.toHaveBeenCalled()
    expect(onFlip).not.toHaveBeenCalled()
  })

  it('names a static card by its face, or as a face-down image', () => {
    const { rerender } = render(<Card front={<span>Ace</span>} faceDown={true} />)
    expect(screen.getByRole('img', { name: 'Face-down card' })).toBeInTheDocument()

    rerender(<Card front={<span>Ace</span>} faceDown={false} />)
    expect(screen.queryByRole('img')).not.toBeInTheDocument()
    expect(screen.getByTestId('card')).toHaveTextContent('Ace')

    rerender(<Card front={<span>A</span>} label='Ace of spades' />)
    expect(screen.getByRole('img', { name: 'Ace of spades' })).toBeInTheDocument()
  })

  it('names a face-up button by its printed text first, then the label', () => {
    const { rerender } = render(
      <Card front={<span>1 PING</span>} label='low card' onClick={() => {}} />,
    )
    // Label in name (WCAG 2.5.3): the visible text leads the accessible name.
    expect(screen.getByRole('button', { name: '1 PING low card' })).toBeInTheDocument()

    rerender(<Card front={<span>1 PING</span>} onClick={() => {}} />)
    expect(screen.getByRole('button', { name: '1 PING' })).toBeInTheDocument()

    rerender(
      <Card front={<span>1 PING</span>} label='low card' faceDown={true} onClick={() => {}} />,
    )
    expect(screen.getByRole('button', { name: 'Face-down card' })).toBeInTheDocument()
  })

  it('marks disabled via data attribute', () => {
    render(<Card front={<span>Ace</span>} disabled={true} />)
    expect(screen.getByTestId('card')).toHaveAttribute('data-disabled', 'true')
  })
})
