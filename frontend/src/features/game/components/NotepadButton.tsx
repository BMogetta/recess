import { useFormatForAria, useFormatForDisplay } from '@tanstack/react-hotkeys'
import { useTranslation } from 'react-i18next'
import { useEffectiveAppHotkeys } from '@/features/shortcuts/useEffectiveAppHotkeys'
import { useSettingsStore } from '@/stores/settingsStore'
import { Icon } from '@/ui/icons'
import type { TableNotepad } from '@/ui/notepad'
import { GLOBAL_HOTKEYS } from '@/ui/shortcuts'
import { testId } from '@/utils/testId'

/** Top bar toggle of the private table notepad, showing the player's key. */
export function NotepadButton({ notepad }: { notepad: TableNotepad }) {
  const { t } = useTranslation()
  const bound = (useEffectiveAppHotkeys()['global.notepad'] ?? GLOBAL_HOTKEYS['global.notepad'])
    .hotkey
  // A single character key is suspended while single-key shortcuts are off.
  const singleKeys = useSettingsStore(s => s.settings.single_key_shortcuts)
  const key = !singleKeys && typeof bound === 'string' && bound.length === 1 ? null : bound
  const formatForAria = useFormatForAria()
  const formatForDisplay = useFormatForDisplay()

  return (
    <button
      ref={notepad.triggerRef}
      type='button'
      className='btn btn-ghost btn-sm'
      onClick={notepad.toggle}
      aria-label={t('notepad.open')}
      aria-expanded={notepad.open}
      aria-controls={notepad.open ? notepad.panelId : undefined}
      aria-keyshortcuts={key ? formatForAria(key) : undefined}
      title={key ? t('notepad.openTitle', { keys: formatForDisplay(key) }) : t('notepad.open')}
      {...testId('notepad-btn')}
    >
      <Icon name='notepad' />
    </button>
  )
}
