#!/usr/bin/env node
// Checks the CLAUDE.md CSS rules that Biome has no rule for, in every .css
// file under frontend/src:
//
//   - @media, @container and @import media queries are desktop-first: no
//     min-width (nor min-device-width, min-inline-size or the range forms
//     width >= N, N <= width). Container queries may use any width.
//   - @media widths are one of the page breakpoints (640/768/1024/1280px).
//
// matchMedia queries in TypeScript are out of scope.
//
// !important is Biome's noImportantStyles. outline: none is not checked yet
// (#757). Exits 1 on any finding.
// Usage: node scripts/check-css-rules.mjs [root]  (default frontend/src)
// Tests: node --test scripts/check-css-rules.test.mjs

import { readdirSync, readFileSync, realpathSync } from 'node:fs'
import { join, relative } from 'node:path'

const BREAKPOINTS = new Set(['640px', '768px', '1024px', '1280px'])
const root = process.argv[2] ?? join(import.meta.dirname, '..', 'frontend', 'src')

function cssFiles(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap(e => {
    const p = join(dir, e.name)
    if (e.isDirectory()) return e.name === 'node_modules' ? [] : cssFiles(p)
    return e.name.endsWith('.css') ? [p] : []
  })
}

// Blanks comments but keeps newlines, so offsets still map to line numbers.
function stripComments(src) {
  return src.replace(/\/\*[\s\S]*?\*\//g, m => m.replace(/[^\n]/g, ' '))
}

function lineOf(src, index) {
  return src.slice(0, index).split('\n').length
}

// A width feature in one parenthesized media condition: width, device-width
// or inline-size, with or without a min-/max- prefix.
const FEATURE = String.raw`(?:min-|max-)?(?:device-)?(?:width|inline-size)`
const NAMED = new RegExp(String.raw`^\s*(min-|max-)?(?:device-)?(?:width|inline-size)\s*:\s*(.+?)\s*$`)
const HAS_FEATURE = new RegExp(String.raw`(?:^|[^-\w])${FEATURE}(?![-\w])`)
// Range syntax: the feature is the lower-bounded side (width > N, N < width).
const RANGE_MIN = /(?:width|inline-size)\s*>|<=?\s*(?:device-)?(?:width|inline-size)\b/

// Checks one condition group; returns the min-width flag and its values.
function condition(group) {
  const named = group.match(NAMED)
  if (named) return { min: named[1] === 'min-', values: [named[2]] }
  if (!HAS_FEATURE.test(group) || !/[<>]/.test(group)) return null
  const values = group
    .split(/<=|>=|<|>/)
    .map(v => v.trim())
    .filter(v => v && !HAS_FEATURE.test(v))
  return { min: RANGE_MIN.test(group), values }
}

export function check(src) {
  const text = stripComments(src)
  const findings = []

  // @import media lists are media queries too.
  for (const m of text.matchAll(/@(media|container|import)\b([^{;]*)/gi)) {
    const kind = m[1].toLowerCase() === 'container' ? 'container' : 'media'
    const prelude = m[2].toLowerCase()
    const line = lineOf(text, m.index)
    for (const g of prelude.matchAll(/\(([^()]*)\)/g)) {
      const c = condition(g[1])
      if (!c) continue
      if (c.min) {
        findings.push({ line, msg: `@${kind} uses min-width: write desktop-first max-width queries` })
      }
      if (kind !== 'media') continue
      for (const value of c.values) {
        if (!BREAKPOINTS.has(value)) {
          findings.push({ line, msg: `@media width ${value} is not a page breakpoint (640/768/1024/1280px)` })
        }
      }
    }
  }
  return findings
}

// realpath: argv[1] keeps symlinks, import.meta.filename does not.
if (process.argv[1] && realpathSync(process.argv[1]) === import.meta.filename) {
  let total = 0
  for (const file of cssFiles(root)) {
    for (const f of check(readFileSync(file, 'utf8'))) {
      console.log(`${relative(process.cwd(), file)}:${f.line}: ${f.msg}`)
      total++
    }
  }
  if (total > 0) {
    console.log(`\n${total} CSS rule violation(s) (CLAUDE.md, Responsive).`)
    process.exit(1)
  }
}
