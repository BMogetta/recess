import { useFormatForAria, useFormatForDisplay } from '@tanstack/react-hotkeys'
import { useTranslation } from 'react-i18next'
import { useEffectiveAppHotkeys } from '@/features/shortcuts/useEffectiveAppHotkeys'
import { useSettingsStore } from '@/stores/settingsStore'
import { Icon } from '@/ui/icons'
import { GLOBAL_HOTKEYS, useActionHotkeys } from '@/ui/shortcuts'
import { testId } from '@/utils/testId'
import styles from './Notepad.module.css'
import { NOTEPAD_PANEL_ID, NOTEPAD_TOGGLE_ID, toggleNotepad, useNotepad } from './store'

/**
 * Navbar toggle of the private notepad, on every page with the navbar. It
 * also registers the rebindable `global.notepad` key, shows the player's
 * key in its title, and carries a dot while the note has text.
 */
export function NotepadButton({ className }: { className: string }) {
  const { t } = useTranslation()
  const open = useNotepad(s => s.open)
  const hasText = useNotepad(s => s.text.trim() !== '')
  const bound = (useEffectiveAppHotkeys()['global.notepad'] ?? GLOBAL_HOTKEYS['global.notepad'])
    .hotkey
  // A single character key is suspended while single-key shortcuts are off.
  const singleKeys = useSettingsStore(s => s.settings.single_key_shortcuts)
  const key = !singleKeys && typeof bound === 'string' && bound.length === 1 ? null : bound
  const formatForAria = useFormatForAria()
  const formatForDisplay = useFormatForDisplay()

  useActionHotkeys([{ hotkey: GLOBAL_HOTKEYS['global.notepad'], run: toggleNotepad }])

  const label = hasText ? t('notepad.openWithText') : t('notepad.open')
  return (
    <button
      id={NOTEPAD_TOGGLE_ID}
      type='button'
      className={className}
      onClick={toggleNotepad}
      aria-label={label}
      aria-expanded={open}
      aria-controls={open ? NOTEPAD_PANEL_ID : undefined}
      aria-keyshortcuts={key ? formatForAria(key) : undefined}
      title={key ? t('notepad.openTitle', { keys: formatForDisplay(key) }) : t('notepad.open')}
      {...testId('notepad-btn')}
    >
      <Icon name='notepad' />
      {hasText && <span className={styles.dot} aria-hidden='true' {...testId('notepad-dot')} />}
    </button>
  )
}
