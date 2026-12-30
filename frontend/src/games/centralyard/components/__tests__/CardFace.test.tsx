import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { i18n } from '@/lib/i18n'
import { CardFace } from '../CardFace'

describe('CardFace', () => {
  it('tells the stylesheet how long the longest word of the name is', () => {
    render(<CardFace card='GOOD_CIGS' tid='cigs' />)
    const face = screen.getByTestId('cigs')
    expect(face).toHaveTextContent('Cigarettes')
    expect(face.style.getPropertyValue('--cy-name-chars')).toBe('10')
  })

  it('measures words, not the whole name, for multi-word names', () => {
    render(<CardFace card='UTIL_GUARD' tid='guard' />)
    // "Bribed Guard": the name may wrap between words, so "Bribed" sets the size.
    expect(screen.getByTestId('guard').style.getPropertyValue('--cy-name-chars')).toBe('6')
  })

  it('follows the language', async () => {
    await i18n.changeLanguage('es')
    try {
      render(<CardFace card='GOOD_CIGS' tid='cigs-es' />)
      expect(screen.getByTestId('cigs-es').style.getPropertyValue('--cy-name-chars')).toBe('11')
    } finally {
      await i18n.changeLanguage('en')
    }
  })
})
