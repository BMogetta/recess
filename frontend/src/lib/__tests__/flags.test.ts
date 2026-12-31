import { describe, expect, it, vi } from 'vitest'
import { renderRuntimeConfig } from '../../../vite-plugins/runtimeConfig'
import { FLAGS_PATH, type RuntimeConfig, resolveFlagsConfig } from '../flags'

const ORIGIN = 'https://recess.example.com'
const TOKEN = 'default:development.0123abcd'

/** Runs a rendered /config.js the way the browser does and returns what it set. */
function evaluate(script: string): RuntimeConfig | undefined {
  const target: { __RECESS_CONFIG__?: RuntimeConfig } = {}
  new Function('window', script)(target)
  return target.__RECESS_CONFIG__
}

describe('resolveFlagsConfig', () => {
  it('reads flags from the same-origin path, whatever the host', () => {
    expect(resolveFlagsConfig({ unleashFrontendToken: TOKEN }, ORIGIN).config.url).toBe(
      `${ORIGIN}${FLAGS_PATH}`,
    )
    expect(
      resolveFlagsConfig({ unleashFrontendToken: TOKEN }, 'http://localhost:3000').config.url,
    ).toBe('http://localhost:3000/flags')
  })

  it('starts the client with the runtime token', () => {
    const { config, startClient } = resolveFlagsConfig(
      { unleashFrontendToken: ` ${TOKEN} ` },
      ORIGIN,
    )
    expect(startClient).toBe(true)
    expect(config.clientKey).toBe(TOKEN)
    expect(config.appName).toBe('frontend')
    expect(config.refreshInterval).toBe(15)
  })

  it.each([
    ['no runtime config', undefined],
    ['no token', {}],
    ['an empty token', { unleashFrontendToken: '' }],
    ['a blank token', { unleashFrontendToken: '   ' }],
    ['a token that is not a string', { unleashFrontendToken: 42 }],
  ])('never starts the client with %s', (_, runtime) => {
    const { config, startClient } = resolveFlagsConfig(runtime, ORIGIN)
    expect(startClient).toBe(false)
    // The Unleash client throws on an empty key even when it never starts.
    expect(config.clientKey).not.toBe('')
  })
})

describe('/config.js rendered by the dev server', () => {
  it('hands the token to the client', () => {
    const runtime = evaluate(renderRuntimeConfig({ UNLEASH_FRONTEND_TOKEN: TOKEN }))
    const { config, startClient } = resolveFlagsConfig(runtime, ORIGIN)
    expect(startClient).toBe(true)
    expect(config.clientKey).toBe(TOKEN)
  })

  it('accepts an all-projects frontend token', () => {
    const token = '*:development.0123abcd'
    expect(evaluate(renderRuntimeConfig({ UNLEASH_FRONTEND_TOKEN: token }))).toEqual({
      unleashFrontendToken: token,
    })
  })

  it('leaves flags off without a token', () => {
    const runtime = evaluate(renderRuntimeConfig({}))
    expect(resolveFlagsConfig(runtime, ORIGIN).startClient).toBe(false)
  })

  it('drops a value with characters no token has instead of writing it into the script', () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
    const script = renderRuntimeConfig({ UNLEASH_FRONTEND_TOKEN: '"};alert(1);//' })
    expect(script).not.toContain('alert')
    expect(resolveFlagsConfig(evaluate(script), ORIGIN).startClient).toBe(false)
    expect(warn).toHaveBeenCalledOnce()
    warn.mockRestore()
  })
})
