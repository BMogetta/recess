import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { parse, primitives, type RGBA, raw, THEMES } from './themeTokens'

// Resolves tokens with player preferences applied, by running a small
// cascade over preferences.css: a rule applies when every [data-x="y"] in
// its selector is active, the most specific rule wins and source order breaks
// ties. Rules here always beat the theme blocks of global.css, as they do in
// the browser (same or higher specificity, later source).

// @supports wrappers are unwrapped: their rules come later in source order,
// which is how they win in a browser that supports the condition.
const css = readFileSync(resolve(__dirname, '../preferences.css'), 'utf8')
  .replace(/\/\*[\s\S]*?\*\//g, '')
  .replace(/@supports[^{]*\{([\s\S]*?\}\s*)\}/g, '$1')

/** data-theme value of each skin. */
export const DATA_THEME: Record<string, string> = {
  obsidian: 'dark',
  parchment: 'light',
  slate: 'slate',
  ivory: 'ivory',
}

interface Rule {
  attrs: Record<string, string>
  decls: Record<string, string>
  order: number
}

const RULES: Rule[] = []
for (const m of css.matchAll(/([^{}]+)\{([^}]*)\}/g)) {
  const decls: Record<string, string> = {}
  for (const d of m[2].split(';')) {
    const i = d.indexOf(':')
    if (i > 0) decls[d.slice(0, i).trim()] = d.slice(i + 1).trim()
  }
  for (const selector of m[1].split(',')) {
    const attrs: Record<string, string> = {}
    const rest = selector.replace(/\[data-([\w-]+)="([^"]+)"\]/g, (_, k: string, v: string) => {
      attrs[k] = v
      return ''
    })
    if (rest.trim() !== '') throw new Error(`unsupported selector in preferences.css: ${selector}`)
    RULES.push({ attrs, decls, order: RULES.length })
  }
}

/** Preference attributes, as lib/preferences.ts sets them (without data-). */
export type Prefs = Partial<
  Record<'accent' | 'contrast' | 'cvd' | 'cursor' | 'font' | 'density' | 'motion', string>
>

/** Whether preferences.css has a rule for exactly these attributes. */
export function hasRule(attrs: Record<string, string>): boolean {
  const key = JSON.stringify(Object.entries(attrs).sort())
  return RULES.some(r => JSON.stringify(Object.entries(r.attrs).sort()) === key)
}

function lookup(theme: string, name: string, prefs: Prefs): string | null {
  const active: Record<string, string> = { theme: DATA_THEME[theme], ...prefs }
  let best: Rule | null = null
  for (const rule of RULES) {
    if (!(name in rule.decls)) continue
    if (!Object.entries(rule.attrs).every(([k, v]) => active[k] === v)) continue
    const spec = Object.keys(rule.attrs).length
    const bestSpec = best ? Object.keys(best.attrs).length : -1
    if (spec > bestSpec || (spec === bestSpec && rule.order > (best?.order ?? -1))) best = rule
  }
  return best ? best.decls[name] : (raw(THEMES[theme], name) ?? raw(primitives, name))
}

/** Raw value of a token after the cascade (no var() resolution). */
export function tokenValue(theme: string, name: string, prefs: Prefs = {}): string {
  const value = lookup(theme, name, prefs)
  if (value === null) throw new Error(`${theme}: ${name} not defined`)
  return value
}

/** Resolves a colour token for a theme and set of preferences. */
export function prefColor(theme: string, name: string, prefs: Prefs = {}): RGBA {
  const value = tokenValue(theme, name, prefs)
  const ref = value.match(/^var\((--[\w-]+)\)$/)
  if (ref) return prefColor(theme, ref[1], prefs)
  const mix = value.match(/^color-mix\(in srgb, var\((--[\w-]+)\) (\d+)%, transparent\)$/)
  if (mix) {
    const [r, g, b, a] = prefColor(theme, mix[1], prefs)
    return [r, g, b, (a * Number(mix[2])) / 100]
  }
  return parse(value)
}
