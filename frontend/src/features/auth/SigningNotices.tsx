import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { onSigningStatus } from '@/lib/authRefresh'
import { useToast } from '@/ui/Toast'

/**
 * Toasts for an auth-service signing outage. A refresh that meets one keeps
 * the player signed in and retries in the background (lib/authRefresh); this
 * says so once per outage, says when sign-in works again, and sends the
 * player to /login if the retry finds the session gone after all. Renders
 * nothing.
 */
export function SigningNotices() {
  const { t } = useTranslation()
  const toast = useToast()
  // The toast context value changes on every provider render; read it
  // through a ref so the listener is registered once.
  const notify = useRef({ toast, t })
  notify.current = { toast, t }

  useEffect(
    () =>
      onSigningStatus(event => {
        const { toast, t } = notify.current
        if (event === 'unavailable') toast.showWarning(t('auth.signingUnavailableNotice'))
        else if (event === 'recovered') toast.showInfo(t('auth.signingRestored'))
        else if (window.location.pathname !== '/login') window.location.href = '/login'
      }),
    [],
  )

  return null
}
