import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { GAME_SHORTCUTS } from '@/games/registry'
import { Icon } from '@/ui/icons'
import { isModalOpen } from '@/ui/isModalOpen'
import { testId } from '@/utils/testId'
import { ShortcutsOverlay } from './ShortcutsOverlay'

/** Typing places: `?` there is a character, not a shortcut. */
function isTypingTarget(el: EventTarget | null): boolean {
  if (!(el instanceof HTMLElement)) return false
  return el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName)
}

/**
 * Opens the keyboard shortcuts overlay on `?` anywhere in the game, except
 * while typing or while another dialog owns the keyboard.
 */
export function useShortcutsKey(onOpen: () => void) {
  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      if (e.key !== '?' || e.defaultPrevented || e.repeat || e.isComposing) return
      // AltGr reports Ctrl+Alt on Windows; some layouts type ? with it.
      const altGr = e.getModifierState?.('AltGraph') ?? false
      if (e.metaKey || (!altGr && (e.ctrlKey || e.altKey))) return
      if (isTypingTarget(e.target) || isModalOpen()) return
      e.preventDefault()
      onOpen()
    }
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  }, [onOpen])
}

/** Small help button for the game top bar; `?` opens the same overlay. */
export function ShortcutsButton({ gameId }: { gameId: string }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const openOverlay = useCallback(() => setOpen(true), [])
  useShortcutsKey(openOverlay)

  return (
    <>
      <button
        type='button'
        className='btn btn-ghost btn-sm'
        onClick={openOverlay}
        aria-label={t('shortcuts.open')}
        aria-haspopup='dialog'
        aria-keyshortcuts='?'
        title={t('shortcuts.openTitle')}
        {...testId('shortcuts-btn')}
      >
        <Icon name='keyboard' />
      </button>
      {open && (
        <ShortcutsOverlay
          gameId={gameId}
          game={GAME_SHORTCUTS[gameId]}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  )
}
