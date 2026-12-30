import { describe, expect, it } from 'vitest'
import { color, contrast, over, THEMES } from '@/styles/__tests__/themeTokens'

// Checks dice and coin tokens so a future palette change cannot silently make
// dice unreadable on the table or the page.

describe('dice and coin contrast in every theme', () => {
  for (const theme of Object.keys(THEMES)) {
    const base = color(theme, '--color-bg-base')
    const surface = color(theme, '--color-bg-surface')
    const table = over(color(theme, '--color-table'), base)

    it(`${theme}: die body stands out from the table and the page (>= 3:1)`, () => {
      const body = color(theme, '--color-dice-body')
      expect(contrast(body, table)).toBeGreaterThanOrEqual(3)
      expect(contrast(body, base)).toBeGreaterThanOrEqual(3)
      expect(contrast(body, surface)).toBeGreaterThanOrEqual(3)
    })

    it(`${theme}: numerals read on the die body (>= 4.5:1)`, () => {
      expect(
        contrast(color(theme, '--color-dice-ink'), color(theme, '--color-dice-body')),
      ).toBeGreaterThanOrEqual(4.5)
      expect(
        contrast(color(theme, '--color-dice-ink'), color(theme, '--color-dice-body-shade')),
      ).toBeGreaterThanOrEqual(4.5)
    })

    it(`${theme}: coin stands out (>= 3:1) and its ink reads (>= 4.5:1)`, () => {
      const face = color(theme, '--color-coin-face')
      expect(contrast(face, table)).toBeGreaterThanOrEqual(3)
      expect(contrast(face, surface)).toBeGreaterThanOrEqual(3)
      expect(contrast(color(theme, '--color-coin-ink'), face)).toBeGreaterThanOrEqual(4.5)
    })
  }
})
