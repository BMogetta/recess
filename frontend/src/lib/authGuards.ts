import { redirect } from '@tanstack/react-router'
import { useAppStore } from '../stores/store'
import type { PlayerRole } from './api'

/**
 * Sign-in errors auth-service reports with a redirect to /?error=<code>. The
 * login page explains them, so the redirect to /login keeps the code. Kept
 * equal to auth-service's list by shared/testdata/auth/login_error_codes.json,
 * which both test suites check.
 */
export const LOGIN_ERROR_CODES = [
  'email_not_allowed',
  'signing_unavailable',
  'invalid_state',
  'access_denied',
  'github_unavailable',
  'email_unverified',
  'account_banned',
  'internal_error',
] as const
export type LoginErrorCode = (typeof LOGIN_ERROR_CODES)[number]

export function isLoginErrorCode(value: unknown): value is LoginErrorCode {
  return (LOGIN_ERROR_CODES as readonly unknown[]).includes(value)
}

interface GuardContext {
  location?: { search?: unknown }
}

export function requireAuth(ctx?: GuardContext) {
  const player = useAppStore.getState().player
  if (player) return
  const search = ctx?.location?.search
  const error =
    search && typeof search === 'object' ? (search as Record<string, unknown>).error : undefined
  if (isLoginErrorCode(error)) throw redirect({ href: `/login?error=${error}` })
  throw redirect({ to: '/login' })
}

export function requireRole(role: Exclude<PlayerRole, 'player'>) {
  const player = useAppStore.getState().player
  const hierarchy = { player: 0, manager: 1, owner: 2 }
  if (!player || hierarchy[player.role] < hierarchy[role]) {
    throw redirect({ to: '/' })
  }
}
