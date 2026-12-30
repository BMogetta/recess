import { useTranslation } from 'react-i18next'
import styles from './LeaderboardPanel.module.css'

const ROWS = 5

export function LeaderboardSkeleton() {
  const { t } = useTranslation()
  return (
    <table className={styles.table} aria-hidden='true'>
      <thead>
        <tr>
          <th>#</th>
          <th>{t('lobby.leaderboard.player')}</th>
          <th>{t('lobby.leaderboard.rating')}</th>
          <th>{t('lobby.leaderboard.gamesShort')}</th>
          <th>{t('lobby.leaderboard.winsShort')}</th>
          <th>{t('lobby.leaderboard.lossesShort')}</th>
          <th>{t('lobby.leaderboard.drawsShort')}</th>
          <th>{t('lobby.leaderboard.winRateShort')}</th>
        </tr>
      </thead>
      <tbody>
        {Array.from({ length: ROWS }, (_, i) => (
          <tr key={i}>
            <td>
              <span className='skeleton' style={{ width: 16, height: 14, display: 'block' }} />
            </td>
            <td>
              <div className={styles.player}>
                <span className='skeleton' style={{ width: 20, height: 20, borderRadius: '50%' }} />
                <span className='skeleton' style={{ width: 80 + (i % 3) * 20, height: 14 }} />
              </div>
            </td>
            <td>
              <span className='skeleton' style={{ width: 40, height: 14, display: 'block' }} />
            </td>
            {Array.from({ length: 5 }, (_, c) => (
              // biome-ignore lint/suspicious/noArrayIndexKey: placeholder cells are positional
              <td key={c}>
                <span className='skeleton' style={{ width: 16, height: 14, display: 'block' }} />
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  )
}
