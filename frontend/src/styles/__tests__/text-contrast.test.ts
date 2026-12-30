import { describe, expect, it } from 'vitest'
import { color, contrast, THEMES } from './themeTokens'

// Text tokens are used on every surface level, so each must reach WCAG AA
// for normal text (4.5:1) on all of them. Hover is the lightest (dark skins)
// or darkest (light skins) surface; passing on it also covers rows and chips
// tinted with the accent glow.
const TEXT_TOKENS = [
  '--color-text-primary',
  '--color-text-secondary',
  '--color-text-muted',
  '--color-interactive',
  '--color-interactive-muted',
  '--color-danger',
  '--color-success',
  '--color-warning',
]
const SURFACES = [
  '--color-bg-base',
  '--color-bg-surface',
  '--color-bg-elevated',
  '--color-bg-hover',
]

describe('text contrast in every theme', () => {
  for (const theme of Object.keys(THEMES)) {
    for (const text of TEXT_TOKENS) {
      it(`${theme}: ${text} reads on every surface (>= 4.5:1)`, () => {
        for (const surface of SURFACES) {
          const ratio = contrast(color(theme, text), color(theme, surface))
          expect(ratio, `${text} on ${surface}`).toBeGreaterThanOrEqual(4.5)
        }
      })
    }

    it(`${theme}: secondary text stays more prominent than muted text`, () => {
      const base = color(theme, '--color-bg-base')
      expect(contrast(color(theme, '--color-text-secondary'), base)).toBeGreaterThan(
        contrast(color(theme, '--color-text-muted'), base),
      )
    })

    it(`${theme}: page background reads on the danger and accent fills (>= 4.5:1)`, () => {
      // Count badges and primary buttons put bg-base text on these fills.
      for (const fill of ['--color-danger', '--color-interactive', '--color-interactive-hover']) {
        const ratio = contrast(color(theme, '--color-bg-base'), color(theme, fill))
        expect(ratio, `bg-base on ${fill}`).toBeGreaterThanOrEqual(4.5)
      }
    })
  }
})
