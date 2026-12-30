import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join } from 'node:path'
import type { Connect, Plugin } from 'vite'

// Serves the Emojibase data the emoji picker (frimousse) reads from our own
// origin, so no request leaves the app for a third-party CDN. The files come
// from the pinned emojibase-data package: the dev server serves them straight
// from node_modules, and a build emits them into dist next to the bundle.
// The URL carries the package version, so nginx can cache it as immutable.

/** App languages the picker loads data for (frimousse locale ids). */
const LOCALES = ['en', 'es'] as const
/** The two files frimousse fetches per locale. */
const FILES = ['data.json', 'messages.json'] as const

const require = createRequire(import.meta.url)
const pkgDir = dirname(require.resolve('emojibase-data/package.json'))
const version: string = JSON.parse(readFileSync(join(pkgDir, 'package.json'), 'utf8')).version

/** Public path of the data, without a trailing slash. */
export const EMOJIBASE_BASE = `/emojibase/${version}`

function servedFiles(): Map<string, string> {
  const files = new Map<string, string>()
  for (const locale of LOCALES) {
    for (const file of FILES) {
      files.set(`${EMOJIBASE_BASE}/${locale}/${file}`, join(pkgDir, locale, file))
    }
  }
  return files
}

function middleware(): Connect.NextHandleFunction {
  const files = servedFiles()
  return (req, res, next) => {
    const path = req.url?.split('?')[0]
    const source = path ? files.get(path) : undefined
    if (!source) return next()
    res.setHeader('Content-Type', 'application/json; charset=utf-8')
    if (req.method === 'HEAD') return res.end()
    res.end(readFileSync(source))
  }
}

export function emojibase(): Plugin {
  return {
    name: 'recess:emojibase',
    config: () => ({
      define: { 'import.meta.env.VITE_EMOJIBASE_URL': JSON.stringify(EMOJIBASE_BASE) },
    }),
    configureServer: server => {
      server.middlewares.use(middleware())
    },
    generateBundle() {
      for (const [path, source] of servedFiles()) {
        this.emitFile({ type: 'asset', fileName: path.slice(1), source: readFileSync(source) })
      }
      this.emitFile({
        type: 'asset',
        fileName: `${EMOJIBASE_BASE.slice(1)}/LICENSE`,
        source: readFileSync(join(pkgDir, 'LICENSE')),
      })
    },
  }
}
