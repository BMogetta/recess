import { readdirSync, readFileSync } from 'node:fs'
import { join, relative, resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

// A var() that names an undefined token falls back to the inherited value
// without any warning (a missing line height token leaves rules text at the
// inherited line height), so every line height token used anywhere must exist
// in global.css.

const SRC = resolve(__dirname, '..', '..')

function cssFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap(entry => {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) return cssFiles(path)
    return entry.name.endsWith('.css') ? [path] : []
  })
}

function stripComments(css: string): string {
  return css.replace(/\/\*[\s\S]*?\*\//g, '')
}

describe('line height tokens', () => {
  it('are defined in global.css wherever they are used', () => {
    const global = stripComments(readFileSync(resolve(__dirname, '..', 'global.css'), 'utf8'))
    // Only :root blocks count: a token declared inside a component or theme
    // block is not defined everywhere it might be used.
    const roots = Array.from(global.matchAll(/(?<![\w\])-]):root\s*\{([^}]*)\}/g), m => m[1]).join(
      '\n',
    )
    const defined = new Set(Array.from(roots.matchAll(/(--[\w-]+)\s*:/g), m => m[1]))
    const missing: string[] = []
    for (const file of cssFiles(SRC)) {
      const css = stripComments(readFileSync(file, 'utf8'))
      for (const m of css.matchAll(/var\((--[\w-]+)/g)) {
        const name = m[1]
        if (name.startsWith('--line-height-') && !defined.has(name)) {
          missing.push(`${relative(SRC, file)}: ${name}`)
        }
      }
    }
    expect(missing).toEqual([])
  })
})
