import { useTranslation } from 'react-i18next'
import { hasGameSettings } from '@/lib/gameSettings'
import { GameSettingsRows } from '@/ui/gamesettings'
import { Icon } from '@/ui/icons'
import { Popover, usePopover } from '@/ui/popover'
import { testId } from '@/utils/testId'
import styles from './GameSettingsButton.module.css'

/**
 * Top bar button that opens the player's settings for this game (the same
 * switches as Settings > Games) without leaving the table. Renders nothing
 * for a game with no settings.
 */
export function GameSettingsButton({ gameId }: { gameId: string }) {
  const { t } = useTranslation()
  const pop = usePopover()
  if (!hasGameSettings(gameId)) return null

  return (
    <>
      <button
        type='button'
        className='btn btn-ghost btn-sm'
        aria-label={t('gameSettings.open')}
        title={t('gameSettings.open')}
        {...pop.triggerProps}
        {...testId('game-settings-btn')}
      >
        <Icon name='settings' />
      </button>
      <Popover
        {...pop.popoverProps}
        placement='bottom-end'
        aria-label={t('gameSettings.title')}
        className={styles.panel}
        testId='game-settings-panel'
      >
        <GameSettingsRows gameId={gameId} />
      </Popover>
    </>
  )
}
