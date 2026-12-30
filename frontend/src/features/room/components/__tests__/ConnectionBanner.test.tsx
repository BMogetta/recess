import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { ConnectionBanner } from '../ConnectionBanner'

describe('ConnectionBanner', () => {
  it('renders nothing when connected', () => {
    const { container } = render(<ConnectionBanner status='connected' />)
    expect(container.innerHTML).toBe('')
  })

  it('shows connecting message', () => {
    render(<ConnectionBanner status='connecting' />)
    expect(screen.getByText('Connecting...')).toBeInTheDocument()
  })

  it('shows reconnecting message', () => {
    render(<ConnectionBanner status='reconnecting' />)
    expect(screen.getByText('Connection lost — reconnecting...')).toBeInTheDocument()
  })

  it('shows disconnected message', () => {
    render(<ConnectionBanner status='disconnected' />)
    expect(screen.getByText('Disconnected. Please refresh the page.')).toBeInTheDocument()
  })

  it('shows the too many tabs message in a live region', () => {
    render(<ConnectionBanner status='too_many_tabs' />)
    const banner = screen.getByRole('status')
    expect(banner).toHaveAttribute('aria-live', 'polite')
    expect(banner).toHaveTextContent('Too many tabs are open')
  })
})
