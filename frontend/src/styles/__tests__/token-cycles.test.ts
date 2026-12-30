import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

// A custom property whose value reaches itself through var() is invalid at
// computed-value time, and everything using it silently falls back to the
// browser default (a cycle in --font-body turns the whole app into Times).
// Checks every token defined in the global stylesheets, across all blocks.

const FILES = ['global.css', 'preferences.css', 'fonts.css']

function definitions(): Map<string, Set<string>> {
  const deps = new Map<string, Set<string>>()
  for (const file of FILES) {
    const css = readFileSync(resolve(__dirname, '..', file), 'utf8').replace(
      /\/\*[\s\S]*?\*\//g,
      '',
    )
    for (const m of css.matchAll(/(--[\w-]+)\s*:([^;{}]+);/g)) {
      const refs = deps.get(m[1]) ?? new Set<string>()
      for (const r of m[2].matchAll(/var\((--[\w-]+)/g)) refs.add(r[1])
      deps.set(m[1], refs)
    }
  }
  return deps
}

describe('design tokens', () => {
  it('have no var() cycles', () => {
    const deps = definitions()
    const cycles: string[] = []
    const visit = (name: string, path: string[]) => {
      if (path.includes(name)) {
        cycles.push([...path.slice(path.indexOf(name)), name].join(' -> '))
        return
      }
      for (const next of deps.get(name) ?? []) visit(next, [...path, name])
    }
    for (const name of deps.keys()) visit(name, [])
    expect(cycles).toEqual([])
  })
})
