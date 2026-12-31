import type { Connect, Plugin } from 'vite'

// Serves /config.js, the runtime config index.html loads before the app
// (src/lib/flags.ts reads it), on the dev and preview servers. In the image,
// docker-entrypoint.d/40-runtime-config.sh writes the same script at
// container start and nginx serves it; keep the two in step. Nothing is
// emitted into dist, so a build never carries one environment's values.

/** Characters an Unleash token can contain (`project:environment.secret`). */
const TOKEN_PATTERN = /^[A-Za-z0-9:._*-]*$/

export function renderRuntimeConfig(env: Record<string, string | undefined>): string {
  let token = (env.UNLEASH_FRONTEND_TOKEN ?? '').replace(/\s/g, '')
  if (!TOKEN_PATTERN.test(token)) {
    console.warn(
      'UNLEASH_FRONTEND_TOKEN has unexpected characters; feature flags stay at their defaults',
    )
    token = ''
  }
  return `window.__RECESS_CONFIG__ = ${JSON.stringify({ unleashFrontendToken: token })};\n`
}

function middleware(): Connect.NextHandleFunction {
  return (req, res, next) => {
    if (req.url?.split('?')[0] !== '/config.js') return next()
    res.setHeader('Content-Type', 'text/javascript; charset=utf-8')
    res.setHeader('Cache-Control', 'no-store')
    if (req.method === 'HEAD') return res.end()
    res.end(renderRuntimeConfig(process.env))
  }
}

export function runtimeConfig(): Plugin {
  return {
    name: 'recess:runtime-config',
    configureServer: server => {
      server.middlewares.use(middleware())
    },
    configurePreviewServer: server => {
      server.middlewares.use(middleware())
    },
  }
}
