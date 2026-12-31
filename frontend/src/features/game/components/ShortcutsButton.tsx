import { useFormatForAria, useFormatForDisplay } from '@tanstack/react-hotkeys'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { useEffectiveAppHotkeys } from '@/features/shortcuts/useEffectiveAppHotkeys'
import { useSettingsStore } from '@/stores/settingsStore'
import { Icon } from '@/ui/icons'
import { GLOBAL_HOTKEYS, useShortcutsHelp } from '@/ui/shortcuts'
import { testId } from '@/utils/testId'

/**
 * Small help button for the game top bar. It opens the app's shortcuts
 * overlay (the help key does the same on any page) and, while mounted, tells
 * the overlay which game is on screen so it adds that game's keys.
 */
export function ShortcutsButton({ gameId }: { gameId: string }) {
  const { t } = useTranslation()
  const setOpen = useShortcutsHelp(s => s.setOpen)
  const setGameId = useShortcutsHelp(s => s.setGameId)
  // The player's binding of the help key, for the tooltip and assistive tech.
  const bound = (useEffectiveAppHotkeys()['global.help'] ?? GLOBAL_HOTKEYS['global.help']).hotkey
  // A single character help key is suspended while single-key shortcuts are off.
  const singleKeys = useSettingsStore(s => s.settings.single_key_shortcuts)
  const help = !singleKeys && typeof bound === 'string' && bound.length === 1 ? null : bound
  const formatForAria = useFormatForAria()
  const formatForDisplay = useFormatForDisplay()

  useEffect(() => {
    setGameId(gameId)
    return () => setGameId(null)
  }, [gameId, setGameId])

  return (
    <button
      type='button'
      className='btn btn-ghost btn-sm'
      onClick={() => setOpen(true)}
      aria-label={t('shortcuts.open')}
      aria-haspopup='dialog'
      aria-keyshortcuts={help ? formatForAria(help) : undefined}
      title={
        help ? t('shortcuts.openTitle', { keys: formatForDisplay(help) }) : t('shortcuts.open')
      }
      {...testId('shortcuts-btn')}
    >
      <Icon name='keyboard' />
    </button>
  )
}
