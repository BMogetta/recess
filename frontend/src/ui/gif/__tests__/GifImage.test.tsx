import { fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Gif } from '@/lib/schema-generated.zod'
import { GifImage } from '../GifImage'

const motion = vi.hoisted(() => ({ reduce: false }))
vi.mock('@/hooks/useMotionPreference', () => ({
  useReducedMotionPreference: () => motion.reduce,
}))

const GIF: Gif = {
  id: 'abc',
  title: 'Dance',
  url: 'https://media1.giphy.com/media/abc/200w.webp',
  still_url: 'https://media1.giphy.com/media/abc/200w_s.gif',
  width: 200,
  height: 150,
}

beforeEach(() => {
  motion.reduce = false
})

describe('GifImage', () => {
  it('plays without reduce motion and can be paused', () => {
    render(<GifImage gif={GIF} interactive={true} />)
    const img = screen.getByRole('img', { name: 'Dance' })
    expect(img.getAttribute('src')).toBe(GIF.url)
    expect(img.getAttribute('width')).toBe('200')

    fireEvent.click(screen.getByRole('button', { name: 'Pause GIF: Dance' }))
    expect(img.getAttribute('src')).toBe(GIF.still_url)
    const toggle = screen.getByRole('button', { name: 'Play GIF: Dance' })
    expect(toggle.getAttribute('aria-pressed')).toBe('false')
    // A paused GIF stays still on hover.
    fireEvent.pointerEnter(toggle)
    expect(img.getAttribute('src')).toBe(GIF.still_url)
  })

  it('shows the still frame under reduce motion until hovered or tapped', () => {
    motion.reduce = true
    render(<GifImage gif={GIF} interactive={true} />)
    const img = screen.getByRole('img', { name: 'Dance' })
    const toggle = screen.getByRole('button', { name: 'Play GIF: Dance' })
    expect(img.getAttribute('src')).toBe(GIF.still_url)

    fireEvent.pointerEnter(toggle)
    expect(img.getAttribute('src')).toBe(GIF.url)
    fireEvent.pointerLeave(toggle)
    expect(img.getAttribute('src')).toBe(GIF.still_url)

    // A tap (pointer enter, then click) plays it, a second tap stops it.
    fireEvent.pointerEnter(toggle)
    fireEvent.click(toggle)
    expect(img.getAttribute('src')).toBe(GIF.url)
    expect(toggle.getAttribute('aria-pressed')).toBe('true')
    fireEvent.click(toggle)
    expect(img.getAttribute('src')).toBe(GIF.still_url)
  })

  it('is a plain image in the picker and plays when the parent says so', () => {
    motion.reduce = true
    const { rerender } = render(<GifImage gif={GIF} />)
    expect(screen.queryByRole('button')).toBeNull()
    expect(screen.getByRole('img').getAttribute('src')).toBe(GIF.still_url)
    rerender(<GifImage gif={GIF} playing={true} />)
    expect(screen.getByRole('img').getAttribute('src')).toBe(GIF.url)
  })
})
