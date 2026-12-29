import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { DesignPage } from '../DesignPage'

afterEach(() => {
  document.documentElement.removeAttribute('data-theme')
})

describe('DesignPage theme toggle', () => {
  it('applies each skin through its real data-theme value', () => {
    render(<DesignPage />)
    fireEvent.click(screen.getByRole('button', { name: 'parchment' }))
    expect(document.documentElement.getAttribute('data-theme')).toBe('light')
    fireEvent.click(screen.getByRole('button', { name: 'obsidian' }))
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    fireEvent.click(screen.getByRole('button', { name: 'ivory' }))
    expect(document.documentElement.getAttribute('data-theme')).toBe('ivory')
  })

  it('restores the previous theme on unmount', () => {
    document.documentElement.setAttribute('data-theme', 'slate')
    const { unmount } = render(<DesignPage />)
    fireEvent.click(screen.getByRole('button', { name: 'parchment' }))
    unmount()
    expect(document.documentElement.getAttribute('data-theme')).toBe('slate')
  })
})
