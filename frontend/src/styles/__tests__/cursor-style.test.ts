import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { CursorStyle } from '@/lib/preferences'
import { tokenValue } from './preferenceTokens'

// The cursor style preference swaps each --cursor-* token for an image from
// public/cursors/<set>/. A wrong path or hotspot fails silently in the
// browser (it shows the fallback keyword or clicks off target), so this
// checks every set against the files on disk.

const PUBLIC = resolve(__dirname, '..', '..', '..', 'public', 'cursors')
const SETS = Object.values(CursorStyle).filter(s => s !== CursorStyle.System)

/** Token suffix, image name and the keyword it falls back to. */
const TOKENS: [string, string, string][] = [
  ['auto', 'default', 'auto'],
  ['default', 'default', 'default'],
  ['pointer', 'pointer', 'pointer'],
  ['text', 'text', 'text'],
  ['grab', 'grab', 'grab'],
  ['grabbing', 'grabbing', 'grabbing'],
  ['not-allowed', 'not-allowed', 'not-allowed'],
  ['wait', 'wait', 'wait'],
  ['progress', 'progress', 'progress'],
]

const css = readFileSync(resolve(__dirname, '..', 'preferences.css'), 'utf8')
const globalCss = readFileSync(resolve(__dirname, '..', 'global.css'), 'utf8')

function pngSize(path: string): [number, number] {
  const buf = readFileSync(path)
  return [buf.readUInt32BE(16), buf.readUInt32BE(20)]
}

describe('cursor style', () => {
  it('defaults every token to its system keyword in global.css', () => {
    for (const [token, , keyword] of TOKENS) {
      expect(globalCss).toContain(`--cursor-${token}: ${keyword};`)
    }
  })

  it('has a public/cursors folder with a licence for each set and nothing else', () => {
    const dirs = readdirSync(PUBLIC, { withFileTypes: true })
      .filter(e => e.isDirectory())
      .map(e => e.name)
    expect(dirs.sort()).toEqual([...SETS].sort())
    for (const set of SETS) expect(existsSync(resolve(PUBLIC, set, 'LICENSE.txt')), set).toBe(true)
  })

  for (const set of SETS) {
    describe(set, () => {
      for (const [token, image, keyword] of TOKENS) {
        it(`maps --cursor-${token} to ${image} at 1x and 2x, falling back to ${keyword}`, () => {
          const one = `url("/cursors/${set}/${image}.png")`
          const two = `url("/cursors/${set}/${image}@2x.png")`
          const value = tokenValue('obsidian', `--cursor-${token}`, { cursor: set })
          const m = value.match(
            /^image-set\(\s*(url\("[^"]+"\)) 1x,\s*(url\("[^"]+"\)) 2x\s*\)\s+(\d+)\s+(\d+),\s*([\w-]+)$/,
          )
          expect(m, value).not.toBeNull()
          if (!m) return
          expect([m[1], m[2], m[5]]).toEqual([one, two, keyword])
          // Browsers without image-set in cursor get the 1x image, same hotspot.
          expect(css).toContain(`--cursor-${token}: ${one} ${m[3]} ${m[4]}, ${keyword};`)

          expect(pngSize(resolve(PUBLIC, set, `${image}.png`))).toEqual([32, 32])
          expect(pngSize(resolve(PUBLIC, set, `${image}@2x.png`))).toEqual([64, 64])
          for (const n of [m[3], m[4]]) {
            expect(Number(n)).toBeGreaterThanOrEqual(0)
            expect(Number(n)).toBeLessThan(32)
          }
        })
      }

      it('keeps the system cursors under high contrast', () => {
        for (const [token, , keyword] of TOKENS) {
          expect(
            tokenValue('obsidian', `--cursor-${token}`, { cursor: set, contrast: 'high' }),
          ).toBe(keyword)
        }
      })
    })
  }
})
