import { useTranslation } from 'react-i18next'
import { testId } from '@/utils/testId'
import styles from './RoundStandings.module.css'

/** @package */
export interface StandingRow {
  id: string
  username: string
  tokens: number
  tokensToWin: number
  /** Won the round (or the match, in the match summary). */
  isWinner: boolean
  earnedBackdoorBonus: boolean
}

interface Props {
  rows: StandingRow[]
  /** Label of the winner tag ("Round winner", "Winner"). */
  winnerTag: string
}

/** Backdoor bonus note and each player's Access Tokens. @package */
export function RoundStandings({ rows, winnerTag }: Props) {
  const { t } = useTranslation()
  const bonus = rows.filter(p => p.earnedBackdoorBonus)
  return (
    <>
      {bonus.length > 0 && (
        <div className={styles.backdoorBonus} {...testId('ra-summary-backdoor')}>
          <span className={styles.backdoorLabel}>{t('rootaccess.backdoorBonus')}</span>
          <span className={styles.backdoorNames}>
            {t('rootaccess.earnedToken', { name: bonus.map(p => p.username).join(', ') })}
          </span>
        </div>
      )}
      <ul className={styles.standings} {...testId('ra-summary-standings')}>
        {rows.map(p => (
          <li key={p.id} className={styles.playerRow} data-winner={p.isWinner || undefined}>
            <span className={styles.playerName}>{p.username}</span>
            {p.isWinner && <span className={styles.winnerTag}>{winnerTag}</span>}
            <span className={styles.tokenTrack} aria-hidden='true'>
              {Array.from({ length: p.tokensToWin }).map((_, i) => (
                <span
                  // biome-ignore lint/suspicious/noArrayIndexKey: tokens are positional slots
                  key={i}
                  className={styles.token}
                  data-filled={i < p.tokens || undefined}
                />
              ))}
            </span>
            <span className={styles.tokenCount}>
              <span className={styles.srOnly}>{t('rootaccess.summary.tokens')} </span>
              {t('rootaccess.tokenCount', { current: p.tokens, total: p.tokensToWin })}
            </span>
          </li>
        ))}
      </ul>
    </>
  )
}
