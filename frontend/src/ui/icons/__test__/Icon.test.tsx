import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Icon } from '../Icon'
import { ICONS } from '../icons'

describe('Icon', () => {
  it('is decorative by default', () => {
    const { container } = render(
      <button type='button' aria-label='Settings'>
        <Icon name='settings' />
      </button>,
    )
    const svg = container.querySelector('svg')
    expect(svg).not.toBeNull()
    expect(svg).toHaveAttribute('aria-hidden', 'true')
    expect(svg).not.toHaveAttribute('role')
    // The button keeps its own name; the icon adds nothing to it.
    expect(screen.getByRole('button')).toHaveAccessibleName('Settings')
  })

  it('exposes an accessible name when given a label', () => {
    render(<Icon name='lock' label='Locked' />)
    const img = screen.getByRole('img', { name: 'Locked' })
    expect(img).not.toHaveAttribute('aria-hidden')
  })

  it('defaults to the md size and accepts the others', () => {
    const { container, rerender } = render(<Icon name='plus' />)
    expect(container.querySelector('svg')).toHaveAttribute('data-size', 'md')
    rerender(<Icon name='plus' size='xs' />)
    expect(container.querySelector('svg')).toHaveAttribute('data-size', 'xs')
  })

  it('draws in currentColor so the theme colours it', () => {
    const { container } = render(<Icon name='bell' />)
    expect(container.querySelector('svg')).toHaveAttribute('stroke', 'currentColor')
  })

  it('keeps the caller class next to its own', () => {
    const { container } = render(<Icon name='clock' className='extra' />)
    expect(container.querySelector('svg')?.getAttribute('class')).toContain('extra')
  })

  it('fills the GitHub mark with currentColor instead of stroking it', () => {
    const { container } = render(<Icon name='github' />)
    const path = container.querySelector('svg path')
    expect(path).toHaveAttribute('fill', 'currentColor')
    expect(path).toHaveAttribute('stroke', 'none')
  })

  it('renders every icon in the set', () => {
    for (const name of Object.keys(ICONS) as (keyof typeof ICONS)[]) {
      const { container, unmount } = render(<Icon name={name} />)
      expect(container.querySelector('svg'), name).not.toBeNull()
      unmount()
    }
  })
})
