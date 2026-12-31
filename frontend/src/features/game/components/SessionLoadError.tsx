import { useTranslation } from 'react-i18next'
import styles from '@/features/errors/errors.module.css'
import { testAttr, testId } from '@/utils/testId'
import { type SessionLoadErrorKind, sessionLoadErrorKind } from '../session-load-error'

const COPY: Record<SessionLoadErrorKind, { title: string; description: string }> = {
  forbidden: {
    title: 'game.loadError.forbiddenTitle',
    description: 'game.loadError.forbiddenDesc',
  },
  not_found: {
    title: 'game.loadError.notFoundTitle',
    description: 'game.loadError.notFoundDesc',
  },
  unavailable: {
    title: 'game.loadError.unavailableTitle',
    description: 'game.loadError.unavailableDesc',
  },
}

interface Props {
  error: unknown
  /** A retry is in flight: the retry button is disabled until it settles. */
  retrying?: boolean
  onRetry: () => void
  onBackToLobby: () => void
}

/**
 * Full-page state shown when the game page's session request fails, in
 * place of the loading screen or the board.
 *
 * @testability
 * - Assert {...testId('session-load-error')} carries `data-kind`.
 * - Assert the retry button ({...testId('session-load-error-retry')}) shows
 *   only for the `unavailable` kind and calls onRetry.
 * - Assert {...testId('session-load-error-lobby')} calls onBackToLobby.
 */
export function SessionLoadError({ error, retrying = false, onRetry, onBackToLobby }: Props) {
  const { t } = useTranslation()
  const kind = sessionLoadErrorKind(error)
  const copy = COPY[kind]

  return (
    <div
      className={`${styles.page} ${styles.inShell}`}
      {...testId('session-load-error')}
      {...testAttr('kind', kind)}
    >
      {kind === 'not_found' && (
        <div className={styles.bigCode} aria-hidden='true'>
          404
        </div>
      )}
      <div className={styles.message} role='alert'>
        <h1 className={styles.heading}>{t(copy.title)}</h1>
        <p className={styles.description}>{t(copy.description)}</p>
      </div>
      <div className={styles.actions}>
        {kind === 'unavailable' && (
          <button
            type='button'
            className='btn btn-primary'
            onClick={onRetry}
            disabled={retrying}
            aria-busy={retrying}
            {...testId('session-load-error-retry')}
          >
            {t('common.tryAgain')}
          </button>
        )}
        <button
          type='button'
          className={kind === 'unavailable' ? 'btn btn-ghost' : 'btn btn-primary'}
          onClick={onBackToLobby}
          {...testId('session-load-error-lobby')}
        >
          {t('game.backToLobby')}
        </button>
      </div>
    </div>
  )
}
