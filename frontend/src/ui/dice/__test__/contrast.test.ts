import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

// Reads the theme tokens straight from global.css so a future palette change
// cannot silently make dice unreadable on the table or the page.

const css = readFileSync(resolve(__dirname, '../../../styles/global.css'), 'utf8')

type RGBA = [number, number, number, number]

function block(selector: string): string {
  const start = css.indexOf(selector)
  if (start < 0) throw new Error(`no block for ${selector}`)
  const open = css.indexOf('{', start)
  const close = css.indexOf('\n}', open)
  return css.slice(open + 1, close)
}

const primitives = block(':root {')
const THEMES: Record<string, string> = {
  obsidian: block('[data-theme="dark"]'),
  parchment: block('[data-theme="light"]'),
  slate: block('[data-theme="slate"]'),
  ivory: block('[data-theme="ivory"]'),
}

function raw(scope: string, name: string): string | null {
  const m = scope.match(new RegExp(`${name}:\\s*([^;]+);`))
  return m ? m[1].trim() : null
}

function resolveVar(theme: string, name: string): string {
  const value = raw(THEMES[theme], name) ?? raw(primitives, name)
  if (!value) throw new Error(`${theme}: ${name} not defined`)
  const ref = value.match(/^var\((--[\w-]+)\)$/)
  return ref ? resolveVar(theme, ref[1]) : value
}

function parse(color: string): RGBA {
  const hex = color.match(/^#([0-9a-f]{6})$/i)
  if (hex) {
    const n = Number.parseInt(hex[1], 16)
    return [(n >> 16) & 255, (n >> 8) & 255, n & 255, 1]
  }
  const rgba = color.match(/^rgba?\(([^)]+)\)$/)
  if (rgba) {
    const [r, g, b, a = '1'] = rgba[1].split(',').map(x => x.trim())
    return [Number(r), Number(g), Number(b), Number(a)]
  }
  throw new Error(`unsupported colour ${color}`)
}

function over(top: RGBA, base: RGBA): RGBA {
  const a = top[3]
  return [0, 1, 2].map(i => top[i] * a + base[i] * (1 - a)).concat(1) as RGBA
}

function luminance([r, g, b]: RGBA): number {
  const lin = (c: number) => {
    const s = c / 255
    return s <= 0.039_28 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b)
}

function contrast(a: RGBA, b: RGBA): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (hi + 0.05) / (lo + 0.05)
}

function color(theme: string, name: string): RGBA {
  return parse(resolveVar(theme, name))
}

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
