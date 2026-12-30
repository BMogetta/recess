import { useClipboard } from '@/hooks/useClipboard'
import { testId } from '@/utils/testId'
import styles from './VersionBadge.module.css'

/**
 * Text shown in the badge. vite.config.ts always defines VITE_APP_VERSION,
 * so the fallback only covers an empty or missing define.
 */
export function displayVersion(raw: string | undefined): string {
  const v = raw?.trim()
  return v ? v : 'dev'
}

const VERSION = displayVersion(import.meta.env.VITE_APP_VERSION)

export function VersionBadge() {
  const { copy, copied } = useClipboard(1200)

  return (
    <button
      type='button'
      className={`${styles.badge} ${copied ? styles.copied : ''}`}
      onClick={() => copy(VERSION)}
      aria-label={`Build version ${VERSION}. Click to copy.`}
      title={copied ? 'Copied!' : 'Click to copy version'}
      {...testId('version-badge')}
    >
      {copied ? 'copied' : VERSION}
    </button>
  )
}
