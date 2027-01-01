import { describe, expect, it } from 'vitest'
import { sendableText } from '../chatText'

describe('sendableText', () => {
  it('trims the text it keeps', () => {
    expect(sendableText('  hello there \n')).toBe('hello there')
  })

  it('drops text made only of spaces', () => {
    expect(sendableText('')).toBe('')
    expect(sendableText('   \t\n\u00A0\u3000')).toBe('')
  })

  it('drops text made only of invisible characters', () => {
    // Zero width space, zero width joiner, word joiner, Braille blank,
    // Hangul filler, variation selector.
    expect(sendableText('\u200B\u200D\u2060 \u2800\u3164\uFE0F')).toBe('')
  })

  it('keeps emoji sequences that use joiners', () => {
    const family = '\u{1F468}\u200D\u{1F469}\u200D\u{1F467}'
    expect(sendableText(` ${family} `)).toBe(family)
    expect(sendableText('\u2764\uFE0F')).toBe('\u2764\uFE0F')
  })
})
