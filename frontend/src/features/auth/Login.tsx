import { useEffect, useState, useSyncExternalStore } from 'react'
import { useTranslation } from 'react-i18next'
import { auth } from '@/lib/api'
import { isLoginErrorCode, type LoginErrorCode } from '@/lib/authGuards'
import { isSigningUnavailable, onSigningStatus, SIGNING_UNAVAILABLE } from '@/lib/authRefresh'
import { Icon } from '@/ui/icons'
import { testId } from '@/utils/testId'
import styles from './Login.module.css'

function openOAuthPopup(onSuccess: () => void) {
  const width = 500
  const height = 700
  const left = window.screenX + (window.outerWidth - width) / 2
  const top = window.screenY + (window.outerHeight - height) / 2
  const popup = window.open(
    auth.loginUrl,
    'github-oauth',
    `width=${width},height=${height},left=${left},top=${top}`,
  )
  if (!popup) {
    // Popup blocked — fall back to redirect.
    window.location.href = auth.loginUrl
    return
  }

  // Poll until the popup closes (user completed or cancelled OAuth).
  const interval = setInterval(() => {
    if (popup.closed) {
      clearInterval(interval)
      // Check if login succeeded by calling /auth/me.
      auth
        .me()
        .then(() => onSuccess())
        .catch(() => {})
    }
  }, 500)
}

function subscribeSigning(onChange: () => void) {
  return onSigningStatus(() => onChange())
}

export function Login() {
  const { t } = useTranslation()
  const error = new URLSearchParams(window.location.search).get('error')
  const [loading, setLoading] = useState(false)
  // A silent refresh met a signing outage on load: the session is intact,
  // so once a background retry succeeds the player goes straight back in.
  const refreshBlocked = useSyncExternalStore(subscribeSigning, isSigningUnavailable)
  const signingUnavailable = refreshBlocked || error === SIGNING_UNAVAILABLE
  // Other sign-in failures from the GitHub callback; email_not_allowed has
  // its own page and signing_unavailable the outage notice.
  const loginError: LoginErrorCode | null =
    isLoginErrorCode(error) && error !== 'email_not_allowed' && error !== SIGNING_UNAVAILABLE
      ? error
      : null

  useEffect(
    () =>
      onSigningStatus(event => {
        if (event === 'recovered') window.location.href = '/'
      }),
    [],
  )

  if (error === 'email_not_allowed') {
    return <AccessDenied />
  }

  function handleLogin() {
    setLoading(true)
    openOAuthPopup(() => {
      window.location.href = '/'
    })
  }

  return (
    <div className={styles.root}>
      <div className={styles.board} aria-hidden={true}>
        {Array.from({ length: 64 }).map((_, i) => (
          <div key={i} className={styles.cell} style={{ animationDelay: `${(i * 37) % 800}ms` }} />
        ))}
      </div>

      <div className={styles.panel}>
        <header className={styles.header}>
          <div className={styles.emblem} aria-hidden='true'>
            &#9823;
          </div>
          <h1 className={styles.title}>RECESS</h1>
          <p className={styles.subtitle}>{t('auth.subtitle')}</p>
        </header>

        <hr className='divider' />

        <div role='status' {...testId('login-signing-status')}>
          {loginError && (
            <div className={styles.errorBlock} {...testId('login-error')}>
              <p className={styles.errorCode}>{t(`auth.loginErrors.${loginError}.title`)}</p>
              <p className={styles.errorDesc}>{t(`auth.loginErrors.${loginError}.desc`)}</p>
            </div>
          )}
          {signingUnavailable && (
            <div className={styles.errorBlock} {...testId('login-signing-unavailable')}>
              <p className={styles.errorCode}>{t('auth.signingUnavailableTitle')}</p>
              <p className={styles.errorDesc}>{t('auth.signingUnavailableDesc')}</p>
              {refreshBlocked && (
                <p className={styles.errorDesc}>{t('auth.signingUnavailableResume')}</p>
              )}
            </div>
          )}
        </div>

        <div className={styles.actions}>
          <p className={styles.hint}>{t('auth.invitationOnly')}</p>
          <button
            type='button'
            className={`btn btn-primary ${styles.loginBtn}`}
            onClick={handleLogin}
            disabled={loading}
          >
            <Icon name='github' size='lg' />
            {loading ? t('auth.waitingForGithub') : t('auth.loginWithGithub')}
          </button>
        </div>

        <footer className={styles.footer}>
          <span>{t('auth.beta')}</span>
          <span>&middot;</span>
          <span>{t('auth.inviteOnly')}</span>
        </footer>
      </div>
    </div>
  )
}

function AccessDenied() {
  const { t } = useTranslation()
  return (
    <div className={styles.root}>
      <div className={styles.board} aria-hidden={true}>
        {Array.from({ length: 64 }).map((_, i) => (
          <div key={i} className={styles.cell} style={{ animationDelay: `${(i * 73) % 3000}ms` }} />
        ))}
      </div>

      <div className={styles.panel}>
        <header className={styles.header}>
          <div className={styles.emblem} aria-hidden='true'>
            &#9876;&#65039;
          </div>
          <h1 className={styles.title}>RECESS</h1>
          <p className={styles.subtitle}>{t('auth.accessRestricted')}</p>
        </header>

        <hr className='divider' />

        <div className={styles.errorBlock}>
          <p className={styles.errorCode}>{t('auth.emailNotAllowed')}</p>
          <p className={styles.errorDesc}>{t('auth.accessDeniedDesc')}</p>
        </div>

        <div className={styles.actions}>
          <button
            type='button'
            className={`btn btn-ghost ${styles.loginBtn}`}
            onClick={() =>
              openOAuthPopup(() => {
                window.location.href = '/'
              })
            }
          >
            &#8592; {t('auth.tryAnotherAccount')}
          </button>
        </div>

        <footer className={styles.footer}>
          <span>{t('auth.closedBeta')}</span>
          <span>&middot;</span>
          <span>{t('auth.inviteOnly')}</span>
        </footer>
      </div>
    </div>
  )
}
