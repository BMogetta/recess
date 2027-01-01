import { describe, expect, it } from 'vitest'
import codes from '../../../../shared/testdata/auth/login_error_codes.json' with { type: 'json' }
import en from '../../locales/en.json' with { type: 'json' }
import es from '../../locales/es.json' with { type: 'json' }
import { LOGIN_ERROR_CODES } from '../authGuards'

/**
 * The locale keys the login page shows for each code. Two codes have their
 * own screens (Login.tsx); every other code uses auth.loginErrors.<code>.
 */
function textKeys(code: string): string[] {
  if (code === 'email_not_allowed') return ['auth.emailNotAllowed', 'auth.accessDeniedDesc']
  if (code === 'signing_unavailable') {
    return ['auth.signingUnavailableTitle', 'auth.signingUnavailableDesc']
  }
  return [`auth.loginErrors.${code}.title`, `auth.loginErrors.${code}.desc`]
}

function lookup(locale: unknown, key: string): unknown {
  return key
    .split('.')
    .reduce<unknown>(
      (node, part) =>
        node && typeof node === 'object' ? (node as Record<string, unknown>)[part] : undefined,
      locale,
    )
}

describe('login error codes', () => {
  it('match the codes auth-service redirects with (shared fixture)', () => {
    expect([...LOGIN_ERROR_CODES].sort()).toEqual([...codes].sort())
  })

  it.each([
    ['en', en],
    ['es', es],
  ])('each have a title and a description in %s', (_name, locale) => {
    for (const code of LOGIN_ERROR_CODES) {
      for (const key of textKeys(code)) {
        const text = lookup(locale, key)
        expect(typeof text === 'string' && text.trim() !== '', `${key} (${code})`).toBe(true)
      }
    }
  })
})
