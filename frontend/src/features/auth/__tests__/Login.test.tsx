import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { refreshSessionResult, resetAuthRefreshForTests } from '@/lib/authRefresh'
import { i18n } from '@/lib/i18n'
import { Login } from '../Login'

const signingUnavailable = () =>
  Promise.resolve(new Response(JSON.stringify({ error: 'signing_unavailable' }), { status: 503 }))

function setLocation(search: string) {
  Object.defineProperty(window, 'location', {
    value: { href: '', search, pathname: '/login' },
    writable: true,
    configurable: true,
  })
}

const originalLocation = window.location
let mockFetch: ReturnType<typeof vi.fn>

beforeEach(async () => {
  resetAuthRefreshForTests()
  localStorage.clear()
  mockFetch = vi.fn()
  vi.stubGlobal('fetch', mockFetch)
  vi.stubGlobal('navigator', { ...navigator, locks: undefined })
  vi.stubGlobal('BroadcastChannel', undefined)
  await i18n.changeLanguage('en')
})

afterEach(async () => {
  resetAuthRefreshForTests()
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  Object.defineProperty(window, 'location', {
    value: originalLocation,
    writable: true,
    configurable: true,
  })
  await i18n.changeLanguage('en')
})

describe('Login', () => {
  it('shows no signing notice without an outage', () => {
    setLocation('')
    render(<Login />)
    expect(screen.queryByTestId('login-signing-unavailable')).toBeNull()
    expect(screen.getByRole('button', { name: /Continue with GitHub/ })).toBeInTheDocument()
  })

  it('explains error=signing_unavailable from the GitHub callback', () => {
    setLocation('?error=signing_unavailable')
    render(<Login />)
    const status = screen.getByRole('status')
    expect(status).toHaveTextContent('SIGN-IN UNAVAILABLE')
    expect(status).toHaveTextContent(
      'Sign-in is temporarily unavailable. Try again in a few minutes.',
    )
    // The player can try again from here.
    expect(screen.getByRole('button', { name: /Continue with GitHub/ })).toBeInTheDocument()
  })

  it('explains it in Spanish', async () => {
    await i18n.changeLanguage('es')
    setLocation('?error=signing_unavailable')
    render(<Login />)
    expect(screen.getByRole('status')).toHaveTextContent(
      'El inicio de sesión no está disponible por ahora. Inténtalo de nuevo en unos minutos.',
    )
  })

  it.each([
    ['invalid_state', 'SIGN-IN EXPIRED', 'INICIO DE SESIÓN CADUCADO'],
    ['access_denied', 'SIGN-IN CANCELLED', 'INICIO DE SESIÓN CANCELADO'],
    ['github_unavailable', 'GITHUB UNAVAILABLE', 'GITHUB NO DISPONIBLE'],
    ['email_unverified', 'EMAIL NOT VERIFIED', 'EMAIL SIN VERIFICAR'],
    ['account_banned', 'ACCOUNT SUSPENDED', 'CUENTA SUSPENDIDA'],
    ['internal_error', 'SIGN-IN FAILED', 'ERROR AL INICIAR SESIÓN'],
  ])('explains error=%s in English and Spanish', async (code, en, es) => {
    setLocation(`?error=${code}`)
    const { unmount } = render(<Login />)
    expect(screen.getByTestId('login-error')).toHaveTextContent(en)
    // Both the title and the description resolve to text, not a raw key.
    expect(screen.getByTestId('login-error')).not.toHaveTextContent('auth.loginErrors')
    expect(screen.queryByTestId('login-signing-unavailable')).toBeNull()
    expect(screen.getByRole('button', { name: /Continue with GitHub/ })).toBeInTheDocument()
    unmount()

    await i18n.changeLanguage('es')
    render(<Login />)
    expect(screen.getByTestId('login-error')).toHaveTextContent(es)
    expect(screen.getByTestId('login-error')).not.toHaveTextContent('auth.loginErrors')
  })

  it('shows nothing for an unknown error code', () => {
    setLocation('?error=<script>')
    render(<Login />)
    expect(screen.queryByTestId('login-error')).toBeNull()
  })

  it('keeps showing the access denied page for email_not_allowed', () => {
    setLocation('?error=email_not_allowed')
    render(<Login />)
    expect(screen.getByText('EMAIL_NOT_ALLOWED')).toBeInTheDocument()
    expect(screen.queryByTestId('login-signing-unavailable')).toBeNull()
  })

  it('shows the outage from a blocked refresh and goes back in once it recovers', async () => {
    vi.useFakeTimers()
    vi.spyOn(Math, 'random').mockReturnValue(0)
    setLocation('')
    mockFetch.mockImplementation(signingUnavailable)
    await refreshSessionResult()

    render(<Login />)
    const status = screen.getByRole('status')
    expect(status).toHaveTextContent('Try again in a few minutes.')
    expect(status).toHaveTextContent('Your session is still valid.')

    mockFetch.mockResolvedValue({ ok: true })
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000)
    })
    expect(window.location.href).toBe('/')
  })
})
