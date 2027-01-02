#!/usr/bin/env node
// Checks the CLAUDE.md CSS rules that Biome has no rule for, in every .css
// file under frontend/src:
//
//   - @media, @container and @import media queries are desktop-first: no
//     min-width (nor min-device-width, min-inline-size or the range forms
//     width >= N, N <= width). Container queries may use any width.
//   - @media widths are one of the page breakpoints (640/768/1024/1280px).
//   - outline: none comes with a focus ring: a box-shadow on
//     var(--color-focus-ring), either in the same rule or in a :focus or
//     :focus-visible rule of the same file for the same selector. A selector
//     that drops the outline only for :not(:focus-visible) keeps the browser
//     ring and passes. Another cue (a background change, an accent bar) does
//     not count: the ring is what keyboard users look for. A ring under an
//     at-rule covers only an outline removed under the same at-rule.
//   - cursor values that have a --cursor-* token (global.css) use the token,
//     so the cursor style preference reaches them.
//
// matchMedia queries and inline styles in TypeScript are out of scope.
//
// !important is Biome's noImportantStyles. Exits 1 on any finding.
// Usage: node scripts/check-css-rules.mjs [root]  (default frontend/src)
// Tests: node --test scripts/check-css-rules.test.mjs

import { readdirSync, readFileSync, realpathSync } from 'node:fs'
import { join, relative } from 'node:path'

const BREAKPOINTS = new Set(['640px', '768px', '1024px', '1280px'])
// Cursor keywords with a --cursor-<keyword> token in global.css.
const CURSOR_TOKENS = new Set([
  'auto',
  'default',
  'pointer',
  'text',
  'grab',
  'grabbing',
  'not-allowed',
  'wait',
  'progress',
  'ew-resize',
  'ns-resize',
  'nwse-resize',
])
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

// Index just past the quoted string that starts at i.
function skipString(text, i) {
  const q = text[i]
  let j = i + 1
  while (j < text.length && text[j] !== q) j += text[j] === '\\' ? 2 : 1
  return j + 1
}

// At-rules whose blocks hold descriptors or keyframe steps, not selectors.
const NO_SELECTORS =
  /^@(?:-\w+-)?(?:keyframes|font-face|property|counter-style|page|font-feature-values)\b/i

// Every style rule in a stylesheet, as { selectors, decls, index, scope }.
// scope is the chain of enclosing at-rule preludes ('' at top level), so a
// ring that applies only under a media query is not taken for one that
// always applies. A style rule with a nested block is reported: the app CSS
// uses no nesting and this parser does not follow it.
function styleRules(text, findings) {
  const rules = []
  const scopes = [] // { prelude, skip } per open at-rule block
  let start = 0
  let i = 0
  while (i < text.length) {
    const ch = text[i]
    if (ch === '"' || ch === "'") {
      i = skipString(text, i)
      continue
    }
    if (ch === ';') {
      start = i + 1
    } else if (ch === '}') {
      scopes.pop()
      start = i + 1
    } else if (ch === '{') {
      const prelude = text.slice(start, i).trim()
      const skipping = scopes.some(s => s.skip)
      if (prelude.startsWith('@') || skipping) {
        scopes.push({
          prelude: prelude.replace(/\s+/g, ' '),
          skip: skipping || NO_SELECTORS.test(prelude),
        })
        start = i + 1
        i++
        continue
      }
      // Declaration body: up to the closing brace, skipping strings.
      let j = i + 1
      let nested = false
      while (j < text.length && text[j] !== '}') {
        if (text[j] === '"' || text[j] === "'") {
          j = skipString(text, j)
          continue
        }
        if (text[j] === '{') nested = true
        j++
      }
      const index = start + text.slice(start, i).search(/\S/)
      if (nested) {
        findings.push({ line: lineOf(text, index), msg: `${prelude}: nested CSS rules are not supported` })
        let depth = 0
        for (j = i; j < text.length; j++) {
          if (text[j] === '{') depth++
          else if (text[j] === '}' && --depth === 0) break
        }
      } else {
        rules.push({
          selectors: splitTopLevel(prelude, ',').map(normalizeSelector).filter(Boolean),
          decls: declarations(text.slice(i + 1, j)),
          index,
          scope: scopes.map(s => s.prelude).join(' '),
        })
      }
      i = j + 1
      start = i
      continue
    }
    i++
  }
  return rules
}

function declarations(body) {
  const decls = new Map()
  for (const d of splitTopLevel(body, ';')) {
    const colon = d.indexOf(':')
    if (colon === -1) continue
    decls.set(d.slice(0, colon).trim().toLowerCase(), d.slice(colon + 1).trim())
  }
  return decls
}

// Splits on sep outside parentheses, brackets and strings.
function splitTopLevel(str, sep) {
  const parts = []
  let depth = 0
  let from = 0
  for (let i = 0; i < str.length; i++) {
    const ch = str[i]
    if (ch === '"' || ch === "'") i = skipString(str, i) - 1
    else if (ch === '(' || ch === '[') depth++
    else if (ch === ')' || ch === ']') depth--
    else if (ch === sep && depth === 0) {
      parts.push(str.slice(from, i))
      from = i + 1
    }
  }
  parts.push(str.slice(from))
  return parts
}

function normalizeSelector(sel) {
  return sel
    .trim()
    .replace(/\s*([>+~])\s*/g, ' $1 ')
    .replace(/\s+/g, ' ')
}

// [everything before the last compound selector, the last compound], split
// at the last combinator outside parentheses and brackets.
function lastCompound(sel) {
  let depth = 0
  let cut = 0
  for (let i = 0; i < sel.length; i++) {
    const ch = sel[i]
    if (ch === '(' || ch === '[') depth++
    else if (ch === ')' || ch === ']') depth--
    else if (depth === 0 && ' >+~'.includes(ch)) cut = i + 1
  }
  return [sel.slice(0, cut), sel.slice(cut)]
}

const ZERO = /^0(?:\.0+)?[a-z]*$/i
const value = (decls, name) => (decls.get(name) ?? '').replace(/!important/i, '').trim()

// outline: none, a zero width in the shorthand, outline-style: none or
// outline-width: 0. outline: 2px solid transparent (the forced-colors
// fallback) keeps an outline and passes.
function removesOutline(decls) {
  const tokens = value(decls, 'outline').split(/\s+/)
  if (tokens.some(t => /^none$/i.test(t) || ZERO.test(t))) return true
  return /^none\b/i.test(value(decls, 'outline-style')) || ZERO.test(value(decls, 'outline-width'))
}

const hasRing = decls => /var\(\s*--color-focus-ring\s*[,)]/.test(decls.get('box-shadow') ?? '')

// The selector without the :focus / :focus-visible state of the element
// itself (its last compound): ".a .b:focus" and ".a .b:focus-visible" both
// name ".a .b", while ".a:focus .b" (an ancestor's focus) stays as it is.
const FOCUS_STATE = /:focus(?:-visible)?(?![-\w])/g
function withoutFocus(sel) {
  const [head, last] = lastCompound(sel)
  return head + last.replace(FOCUS_STATE, '')
}

function checkFocusRings(text, findings) {
  const rules = styleRules(text, findings)
  // Bare selector -> the scopes a focus rule rings it in.
  const ringed = new Map()
  for (const r of rules) {
    if (!hasRing(r.decls)) continue
    for (const sel of r.selectors) {
      const bare = withoutFocus(sel)
      if (bare === sel) continue
      if (!ringed.has(bare)) ringed.set(bare, new Set())
      ringed.get(bare).add(r.scope)
    }
  }
  for (const r of rules) {
    if (!removesOutline(r.decls) || hasRing(r.decls)) continue
    for (const sel of r.selectors) {
      // Dropped only while the element itself is not keyboard focused.
      if (/:not\(\s*:focus-visible\s*\)/.test(lastCompound(sel)[1])) continue
      // A ring at top level always applies; one under an at-rule covers only
      // an outline removed under the same at-rule.
      const scopes = ringed.get(withoutFocus(sel))
      if (scopes && (scopes.has('') || scopes.has(r.scope))) continue
      findings.push({
        line: lineOf(text, r.index),
        msg: `${sel}: outline: none without a box-shadow ring on var(--color-focus-ring) (same rule, or a :focus or :focus-visible rule for the same selector)`,
      })
    }
  }
}

export function check(src) {
  const text = stripComments(src)
  const findings = []
  checkFocusRings(text, findings)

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

  // The property only: custom properties (--cursor-pointer: pointer) are the
  // token definitions themselves.
  for (const m of text.matchAll(/(?<![-\w])cursor\s*:\s*([^;}]+)/gi)) {
    const value = m[1].trim().toLowerCase()
    if (CURSOR_TOKENS.has(value)) {
      findings.push({
        line: lineOf(text, m.index),
        msg: `cursor: ${value}: write cursor: var(--cursor-${value})`,
      })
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
    console.log(
      `\n${total} CSS rule violation(s) (CLAUDE.md, Responsive, Styling and Accessibility).`,
    )
    process.exit(1)
  }
}
