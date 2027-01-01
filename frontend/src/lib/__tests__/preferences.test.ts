import { MotionGlobalConfig } from 'motion/react'
import { afterEach, describe, expect, it } from 'vitest'
import { scaleTransition } from '@/hooks/useMotionPreference'
import { DEFAULT_SETTINGS } from '../api'
import { applyPreferences, motionMode } from '../preferences'

const ATTRS = [
  'data-font',
  'data-font-size',
  'data-friends-entry',
  'data-accent',
  'data-density',
  'data-table-style',
  'data-table-tilt',
  'data-cursor',
  'data-contrast',
  'data-cvd',
  'data-motion',
]

afterEach(() => {
  applyPreferences(DEFAULT_SETTINGS)
})

describe('applyPreferences', () => {
  it('sets no preference attribute for the defaults', () => {
    applyPreferences(DEFAULT_SETTINGS)
    const html = document.documentElement
    for (const attr of ATTRS) expect(html.hasAttribute(attr), attr).toBe(false)
    expect(html.getAttribute('data-theme')).toBe('dark')
    expect(MotionGlobalConfig.skipAnimations).toBe(false)
  })

  it('mirrors every visual preference onto <html>', () => {
    applyPreferences({
      ...DEFAULT_SETTINGS,
      theme: 'ivory',
      font_family: 'atkinson',
      font_size: 'large',
      accent: 'violet',
      density: 'compact',
      high_contrast: true,
      color_vision: 'deuteranopia',
      animation_speed: 'fast',
      table_style: 'felt',
      table_perspective: 'tilted',
      cursor_style: 'tabletop',
    })
    const html = document.documentElement
    expect(html.getAttribute('data-theme')).toBe('ivory')
    expect(html.getAttribute('data-font')).toBe('atkinson')
    expect(html.getAttribute('data-font-size')).toBe('large')
    expect(html.getAttribute('data-accent')).toBe('violet')
    expect(html.getAttribute('data-density')).toBe('compact')
    expect(html.getAttribute('data-contrast')).toBe('high')
    expect(html.getAttribute('data-cvd')).toBe('deuteranopia')
    expect(html.getAttribute('data-motion')).toBe('fast')
    expect(html.getAttribute('data-table-style')).toBe('felt')
    expect(html.getAttribute('data-table-tilt')).toBe('tilted')
    expect(html.getAttribute('data-cursor')).toBe('tabletop')
  })

  it('maps every bundled cursor set to data-cursor and system to none', () => {
    const html = document.documentElement
    for (const style of ['clean', 'ink', 'tabletop'] as const) {
      applyPreferences({ ...DEFAULT_SETTINGS, cursor_style: style })
      expect(html.getAttribute('data-cursor')).toBe(style)
    }
    applyPreferences({ ...DEFAULT_SETTINGS, cursor_style: 'system' })
    expect(html.hasAttribute('data-cursor')).toBe(false)
  })

  it('marks the header friends entry on <html>, and nothing for the floating one', () => {
    const html = document.documentElement
    applyPreferences({ ...DEFAULT_SETTINGS, friends_entry: 'header' })
    expect(html.getAttribute('data-friends-entry')).toBe('header')
    applyPreferences({ ...DEFAULT_SETTINGS, friends_entry: 'floating' })
    expect(html.hasAttribute('data-friends-entry')).toBe(false)
  })

  it('turns motion off, in CSS and in Motion, for reduce motion or speed none', () => {
    applyPreferences({ ...DEFAULT_SETTINGS, reduce_motion: true, animation_speed: 'fast' })
    expect(document.documentElement.getAttribute('data-motion')).toBe('none')
    expect(MotionGlobalConfig.skipAnimations).toBe(true)
  })
})

describe('motionMode', () => {
  it('lets reduce motion override a faster speed', () => {
    expect(motionMode({ animation_speed: 'normal' })).toBe('normal')
    expect(motionMode({ animation_speed: 'fast' })).toBe('fast')
    expect(motionMode({ animation_speed: 'none' })).toBe('none')
    expect(motionMode({ animation_speed: 'fast', reduce_motion: true })).toBe('none')
  })
})

describe('scaleTransition', () => {
  it('leaves transitions alone at normal speed', () => {
    const t = { duration: 0.4 }
    expect(scaleTransition(t, 1)).toBe(t)
  })

  it('halves tween timing and keeps the spring bounce while settling twice as fast', () => {
    expect(scaleTransition({ duration: 0.4, delay: 0.2, ease: 'easeOut' }, 0.5)).toEqual({
      duration: 0.2,
      delay: 0.1,
      ease: 'easeOut',
    })
    const spring = scaleTransition({ type: 'spring', stiffness: 200, damping: 20 }, 0.5)
    expect(spring).toEqual({ type: 'spring', stiffness: 800, damping: 40 })
    // The damping ratio c / (2 * sqrt(k)) is unchanged.
    expect(40 / (2 * Math.sqrt(800))).toBeCloseTo(20 / (2 * Math.sqrt(200)))
  })

  it('scales per-property transitions too', () => {
    expect(scaleTransition({ duration: 1, opacity: { duration: 0.5 } }, 0.5)).toEqual({
      duration: 0.5,
      opacity: { duration: 0.25 },
    })
  })
})
