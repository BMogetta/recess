import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { refreshSessionResult, resetAuthRefreshForTests } from '@/lib/authRefresh'
import { i18n } from '@/lib/i18n'
import { ToastProvider } from '@/ui/Toast'
import { SigningNotices } from '../SigningNotices'

const signingUnavailable = () =>
  Promise.resolve(new Response(JSON.stringify({ error: 'signing_unavailable' }), { status: 503 }))

const originalLocation = window.location
let mockFetch: ReturnType<typeof vi.fn>

beforeEach(async () => {
  vi.useFakeTimers()
  vi.spyOn(Math, 'random').mockReturnValue(0)
  resetAuthRefreshForTests()
  localStorage.clear()
  mockFetch = vi.fn().mockImplementation(signingUnavailable)
  vi.stubGlobal('fetch', mockFetch)
  vi.stubGlobal('navigator', { ...navigator, locks: undefined })
  vi.stubGlobal('BroadcastChannel', undefined)
  Object.defineProperty(window, 'location', {
    value: { href: '', search: '', pathname: '/' },
    writable: true,
    configurable: true,
  })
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

function renderNotices() {
  return render(
    <ToastProvider>
      <SigningNotices />
    </ToastProvider>,
  )
}

describe('SigningNotices', () => {
  it('announces the outage once, then the recovery, without signing out', async () => {
    renderNotices()
    await act(async () => {
      await refreshSessionResult()
      await refreshSessionResult()
    })
    const region = screen.getByTestId('toast-live-region')
    expect(region).toHaveAttribute('aria-live', 'polite')
    expect(
      screen.getAllByText(/Sign-in is temporarily unavailable\. You are still signed in/),
    ).toHaveLength(1)
    expect(window.location.href).toBe('')

    mockFetch.mockResolvedValue({ ok: true })
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000)
    })
    expect(screen.getByText('Sign-in is available again.')).toBeInTheDocument()
    expect(window.location.href).toBe('')
  })

  it('announces the outage in Spanish', async () => {
    await i18n.changeLanguage('es')
    renderNotices()
    await act(async () => {
      await refreshSessionResult()
    })
    expect(
      screen.getByText(
        'El inicio de sesión no está disponible por ahora. Tu sesión sigue activa; reintentando en segundo plano.',
      ),
    ).toBeInTheDocument()
  })

  it('goes to /login when a retry finds the session gone', async () => {
    renderNotices()
    await act(async () => {
      await refreshSessionResult()
    })
    mockFetch.mockResolvedValue({ ok: false, status: 401 })
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000)
    })
    expect(window.location.href).toBe('/login')
  })
})
