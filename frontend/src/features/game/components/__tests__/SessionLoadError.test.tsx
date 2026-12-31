import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { ApiError, SchemaError } from '@/lib/api'
import { retrySessionLoad, sessionLoadErrorKind } from '../../session-load-error'
import { SessionLoadError } from '../SessionLoadError'

function renderError(error: unknown) {
  const onRetry = vi.fn()
  const onBackToLobby = vi.fn()
  render(<SessionLoadError error={error} onRetry={onRetry} onBackToLobby={onBackToLobby} />)
  return { onRetry, onBackToLobby }
}

describe('sessionLoadErrorKind', () => {
  it('maps 403 to forbidden and 404 to not_found', () => {
    expect(sessionLoadErrorKind(new ApiError(403, 'forbidden'))).toBe('forbidden')
    expect(sessionLoadErrorKind(new ApiError(404, 'not found'))).toBe('not_found')
  })

  it('maps server, network and schema errors to unavailable', () => {
    expect(sessionLoadErrorKind(new ApiError(503, 'unavailable'))).toBe('unavailable')
    expect(sessionLoadErrorKind(new TypeError('Failed to fetch'))).toBe('unavailable')
    expect(sessionLoadErrorKind(new SchemaError('bad shape'))).toBe('unavailable')
  })
})

describe('retrySessionLoad', () => {
  it('never retries a 4xx answer', () => {
    expect(retrySessionLoad(0, new ApiError(403, 'forbidden'))).toBe(false)
    expect(retrySessionLoad(0, new ApiError(404, 'not found'))).toBe(false)
  })

  it('retries server and network errors once', () => {
    expect(retrySessionLoad(0, new ApiError(503, 'unavailable'))).toBe(true)
    expect(retrySessionLoad(1, new ApiError(503, 'unavailable'))).toBe(false)
    expect(retrySessionLoad(0, new TypeError('Failed to fetch'))).toBe(true)
  })
})

describe('SessionLoadError', () => {
  it('tells a 403 caller they cannot watch the game and offers the lobby only', () => {
    const { onBackToLobby } = renderError(new ApiError(403, 'forbidden'))

    expect(screen.getByTestId('session-load-error')).toHaveAttribute('data-kind', 'forbidden')
    expect(screen.getByRole('heading', { name: "You can't watch this game" })).toBeInTheDocument()
    expect(screen.queryByTestId('session-load-error-retry')).not.toBeInTheDocument()

    fireEvent.click(screen.getByTestId('session-load-error-lobby'))
    expect(onBackToLobby).toHaveBeenCalledTimes(1)
  })

  it('shows a not found state for a 404', () => {
    renderError(new ApiError(404, 'not found'))

    expect(screen.getByTestId('session-load-error')).toHaveAttribute('data-kind', 'not_found')
    expect(screen.getByRole('heading', { name: 'Game not found' })).toBeInTheDocument()
    expect(screen.queryByTestId('session-load-error-retry')).not.toBeInTheDocument()
  })

  it('offers to try again on a 5xx', () => {
    const { onRetry, onBackToLobby } = renderError(new ApiError(503, 'user-service unavailable'))

    expect(screen.getByTestId('session-load-error')).toHaveAttribute('data-kind', 'unavailable')
    expect(screen.getByRole('heading', { name: 'Could not load the game' })).toBeInTheDocument()

    fireEvent.click(screen.getByTestId('session-load-error-retry'))
    expect(onRetry).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByTestId('session-load-error-lobby'))
    expect(onBackToLobby).toHaveBeenCalledTimes(1)
  })

  it('disables the retry button while a retry is in flight', () => {
    render(
      <SessionLoadError
        error={new ApiError(503, 'unavailable')}
        retrying={true}
        onRetry={vi.fn()}
        onBackToLobby={vi.fn()}
      />,
    )

    const retry = screen.getByTestId('session-load-error-retry')
    expect(retry).toBeDisabled()
    expect(retry).toHaveAttribute('aria-busy', 'true')
  })

  it('announces only the heading and description', () => {
    renderError(new ApiError(403, 'forbidden'))

    const alert = screen.getByRole('alert')
    expect(alert).toHaveTextContent("You can't watch this game")
    expect(alert).not.toHaveTextContent('Back to Lobby')
  })

  it('offers to try again on a network error', () => {
    renderError(new TypeError('Failed to fetch'))

    expect(screen.getByTestId('session-load-error')).toHaveAttribute('data-kind', 'unavailable')
    expect(screen.getByTestId('session-load-error-retry')).toBeInTheDocument()
  })
})
