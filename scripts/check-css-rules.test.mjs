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
