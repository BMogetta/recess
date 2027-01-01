import { describe, expect, it } from 'vitest'
import { addRecent, MAX_RECENTS } from '../recents'
import { applySkinTone, type EmojiWithSkins, toPickerSkinTone } from '../skinTone'

const WAVE: EmojiWithSkins = {
  emoji: '\u{1F44B}',
  skins: {
    light: '\u{1F44B}\u{1F3FB}',
    'medium-light': '\u{1F44B}\u{1F3FC}',
    medium: '\u{1F44B}\u{1F3FD}',
    'medium-dark': '\u{1F44B}\u{1F3FE}',
    dark: '\u{1F44B}\u{1F3FF}',
  },
}
const GRIN: EmojiWithSkins = { emoji: '\u{1F600}' }
const FLAG: EmojiWithSkins = { emoji: '\u{1F1E6}\u{1F1F7}' }

describe('applySkinTone', () => {
  it('applies the tone to an emoji that supports a modifier', () => {
    expect(applySkinTone(WAVE, 'medium')).toBe('\u{1F44B}\u{1F3FD}')
    expect(applySkinTone(WAVE, 'dark')).toBe('\u{1F44B}\u{1F3FF}')
  })

  it('leaves emoji without toned variants untouched', () => {
    expect(applySkinTone(GRIN, 'medium')).toBe('\u{1F600}')
    expect(applySkinTone(FLAG, 'light')).toBe('\u{1F1E6}\u{1F1F7}')
  })

  it('gives the untoned form for the default tone', () => {
    expect(applySkinTone(WAVE, 'default')).toBe('\u{1F44B}')
    expect(applySkinTone(WAVE, undefined)).toBe('\u{1F44B}')
  })

  it('maps the default tone to frimousse "none"', () => {
    expect(toPickerSkinTone('default')).toBe('none')
    expect(toPickerSkinTone(undefined)).toBe('none')
    expect(toPickerSkinTone('medium-light')).toBe('medium-light')
  })
})

describe('addRecent', () => {
  it('moves a reused emoji to the front without duplicating it', () => {
    expect(addRecent([GRIN, WAVE], WAVE).map(e => e.emoji)).toEqual([WAVE.emoji, GRIN.emoji])
  })

  it('keeps at most MAX_RECENTS entries', () => {
    const many = Array.from({ length: MAX_RECENTS }, (_, i) => ({ emoji: `e${i}` }))
    const next = addRecent(many, GRIN)
    expect(next).toHaveLength(MAX_RECENTS)
    expect(next[0]).toBe(GRIN)
    expect(next[next.length - 1]?.emoji).toBe(`e${MAX_RECENTS - 2}`)
  })
})
