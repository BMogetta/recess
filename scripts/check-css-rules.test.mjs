import assert from 'node:assert/strict'
import { test } from 'node:test'
import { check } from './check-css-rules.mjs'

const msgs = src => check(src).map(f => `${f.line}: ${f.msg}`)

test('accepts desktop-first page breakpoints and other media features', () => {
  const src = `
@media (max-width: 640px) { a { color: red } }
@media (max-width: 1280px) and (pointer: coarse) { a { color: red } }
@media (width <= 768px) { a { color: red } }
@media (prefers-reduced-motion: reduce) { a { color: red } }
@container card (max-width: 84px) { a { color: red } }
`
  assert.deepEqual(msgs(src), [])
})

test('flags min-width queries, media and container alike', () => {
  const src = `@media (min-width: 640px) { a { color: red } }
@container game-table (min-width: 300px) { a { color: red } }
@media (width >= 768px) { a { color: red } }
@media (1024px <= width) { a { color: red } }
`
  const got = msgs(src)
  assert.equal(got.filter(m => m.includes('min-width')).length, 4)
  assert.ok(got[0].startsWith('1: @media uses min-width'))
  assert.ok(got.some(m => m.startsWith('2: @container uses min-width')))
})

test('flags media widths off the page breakpoints, in any unit', () => {
  const src = `a { color: red }
@media (max-width: 900px) { a { color: red } }
@media (max-width: 48rem) { a { color: red } }
@media (width < 700px) { a { color: red } }
`
  assert.deepEqual(msgs(src), [
    '2: @media width 900px is not a page breakpoint (640/768/1024/1280px)',
    '3: @media width 48rem is not a page breakpoint (640/768/1024/1280px)',
    '4: @media width 700px is not a page breakpoint (640/768/1024/1280px)',
  ])
})

test('flags other spellings of a min-width query', () => {
  const src = `@media (MIN-WIDTH: 640px) { a { color: red } }
@media (min-device-width: 768px) { a { color: red } }
@container card (min-inline-size: 84px) { a { color: red } }
@container card (inline-size > 84px) { a { color: red } }
@import url('x.css') screen and (min-width: 1024px);
`
  const got = msgs(src)
  for (const line of [1, 2, 3, 4, 5]) {
    assert.ok(
      got.some(m => m.startsWith(`${line}: `) && m.includes('min-width')),
      `line ${line}: ${got}`,
    )
  }
})

test('checks both bounds of a range', () => {
  const got = msgs('@media (640px <= width <= 700px) { a { color: red } }')
  assert.ok(got.some(m => m.includes('min-width')))
  assert.ok(got.some(m => m.includes('700px is not a page breakpoint')))
  assert.ok(!got.some(m => m.includes('640px is not')))
})

test('ignores queries inside comments', () => {
  assert.deepEqual(msgs('/* @media (min-width: 10px) */\na { color: red }'), [])
})

const RING = 'box-shadow: 0 0 0 3px var(--color-focus-ring)'
const NO_RING =
  'outline: none without a box-shadow ring on var(--color-focus-ring) (same rule, or a :focus or :focus-visible rule for the same selector)'
const focusMsgs = src => msgs(src).filter(m => m.includes('outline: none'))

test('accepts outline: none with a ring in the same rule', () => {
  const src = `.btn:focus-visible { outline: none; ${RING} }
.card:focus-visible {
  outline: none;
  box-shadow:
    0 0 0 3px var(--color-focus-ring),
    0 4px 8px black;
}
`
  assert.deepEqual(focusMsgs(src), [])
})

test('accepts a ring in a separate :focus-visible or :focus rule for the same selector', () => {
  const src = `.input { outline: none }
.input:focus { ${RING} }
.title:focus { outline: none }
.title:focus-visible { outline: none; ${RING} }
.a  >  .b { outline: 0 }
.a > .b:focus-visible { ${RING} }
@media (max-width: 640px) {
  .c { outline: none }
  .c:focus-visible { ${RING} }
}
.d { outline: none }
.d:focus-visible { box-shadow: 0 0 0 3px var(--color-focus-ring, currentColor) }
.e:is(.f, .g) { outline: none }
.e:is(.f, .g):focus-visible { ${RING} }
`
  assert.deepEqual(focusMsgs(src), [])
})

test('does not take a ring that applies only under an at-rule', () => {
  const src = `.a { outline: none }
@media (max-width: 640px) { .a:focus-visible { ${RING} } }
`
  assert.deepEqual(focusMsgs(src), [`1: .a: ${NO_RING}`])
})

test('does not take a ring on a focused ancestor for the element itself', () => {
  const src = `.a .b { outline: none }
.a:focus .b { ${RING} }
.a:not(:focus-visible) .c { outline: none }
`
  assert.deepEqual(focusMsgs(src), [`1: .a .b: ${NO_RING}`, `3: .a:not(:focus-visible) .c: ${NO_RING}`])
})

test('flags every way of removing the outline, but not a transparent outline', () => {
  const src = `.a { outline: 0px }
.b { outline: 1px none }
.c { outline-width: 0 }
.d { outline: none !important }
.e { outline: 2px solid transparent }
`
  assert.deepEqual(
    focusMsgs(src).map(m => m.split(':')[0]),
    ['1', '2', '3', '4'],
  )
})

test('reads strings and skips keyframes and font-face blocks', () => {
  const src = `.a:focus { content: "}"; outline: none }
@keyframes pulse { from { outline: none } to { opacity: 1 } }
@font-face { font-family: x; src: url("a;b.woff2") }
.b[data-x="a,b"] { outline: none }
.b[data-x="a,b"]:focus-visible { ${RING} }
`
  assert.deepEqual(focusMsgs(src), [`1: .a:focus: ${NO_RING}`])
})

test('reports nested rules it cannot follow', () => {
  const got = msgs('.a { color: red; &:focus { outline: none } }')
  assert.ok(got.some(m => m.includes('nested CSS rules are not supported')))
})

test('accepts dropping the outline only for focus that is not keyboard focus', () => {
  assert.deepEqual(focusMsgs('.x:focus:not(:focus-visible) { outline: none }'), [])
})

test('flags outline: none with no ring anywhere', () => {
  const src = `a { color: red }
.slider {
  outline: none;
}
.item { outline-style: none }
`
  assert.deepEqual(focusMsgs(src), [`2: .slider: ${NO_RING}`, `5: .item: ${NO_RING}`])
})

test('does not count another cue or another colour as a ring', () => {
  const src = `.item:focus-visible { outline: none; background: var(--color-bg-hover) }
.row:focus-visible { outline: none; box-shadow: inset 2px 0 0 var(--color-interactive) }
`
  assert.equal(focusMsgs(src).length, 2)
})

test('checks each selector of a list on its own', () => {
  const src = `.menuItem:hover, .menuItem:focus-visible { outline: none }
.menuItem:focus-visible { ${RING} }
`
  assert.deepEqual(focusMsgs(src), [`1: .menuItem:hover: ${NO_RING}`])
})

test('does not take a ring on a pseudo-element or :focus-within for the element itself', () => {
  const src = `.slider { outline: none }
.slider:focus-visible::-webkit-slider-thumb { ${RING} }
.box { outline: none }
.box:focus-within { ${RING} }
`
  assert.equal(focusMsgs(src).length, 2)
})

test('ignores outline: none inside comments', () => {
  assert.deepEqual(focusMsgs('/* .x { outline: none } */\n.y { color: red }'), [])
})

test('flags cursor keywords that have a token, not the tokens themselves', () => {
  const src = `:root { --cursor-pointer: pointer; }
a { cursor: pointer; }
b { cursor:not-allowed }
c { cursor: var(--cursor-grab); }
d { cursor: crosshair; }
e { cursor: none; }
`
  assert.deepEqual(msgs(src), [
    '2: cursor: pointer: write cursor: var(--cursor-pointer)',
    '3: cursor: not-allowed: write cursor: var(--cursor-not-allowed)',
  ])
})
