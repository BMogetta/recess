import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { useSocketStore } from '@/stores/socketStore'
import { useToast } from '@/ui/Toast'

/**
 * App-wide notices about the gateway socket, shown as toasts (announced by
 * the toast aria-live region) on every page. Renders nothing.
 */
export function GatewayNotices() {
  const { t } = useTranslation()
  const toast = useToast()
  const gateway = useSocketStore(s => s.gateway)
  // The toast context value changes on every provider render; read it
  // through a ref so the gateway listener is not re-registered each time.
  const notify = useRef({ toast, t })
  notify.current = { toast, t }

  useEffect(() => {
    if (!gateway) return
    // One notice per streak of refused handshakes, not one per retry.
    let tooManyShown = false
    return gateway.on(event => {
      if (event.type === 'ws_connected') tooManyShown = false
      if (event.type === 'ws_too_many_tabs' && !tooManyShown) {
        tooManyShown = true
        notify.current.toast.showWarning(notify.current.t('common.tooManyTabs'))
      }
    })
  }, [gateway])

  return null
}
