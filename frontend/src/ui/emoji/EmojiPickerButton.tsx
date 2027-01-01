import { Component, lazy, type ReactNode, Suspense, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { usePlayerSettingChange } from '@/hooks/usePlayerSettingChange'
import { emitErrorLog } from '@/lib/telemetry'
import { useSettingsStore } from '@/stores/settingsStore'
import { Icon } from '@/ui/icons'
import { Popover, usePopover } from '@/ui/popover'
import { testId } from '@/utils/testId'
import styles from './EmojiPicker.module.css'
import { addRecent, loadRecents, saveRecents } from './recents'
import { applySkinTone, type EmojiWithSkins } from './skinTone'

// frimousse and the picker load in their own chunk, fetched when a player
// points at or focuses the button (or opens it), so pages with a message
// input do not pay for the picker up front. A failed load is forgotten, so
// Retry (or the next prefetch) fetches it again.
let panelModule: Promise<typeof import('./EmojiPickerPanel')> | null = null

function loadPanel() {
  panelModule ??= import('./EmojiPickerPanel').catch((err: unknown) => {
    panelModule = null
    throw err
  })
  return panelModule
}

function prefetchPanel() {
  loadPanel().catch(() => {})
}

// React.lazy keeps a rejected load for good: a retry needs a new one.
const lazyPanel = () => lazy(() => loadPanel().then(m => ({ default: m.EmojiPickerPanel })))

/**
 * Keeps a failed chunk load (a network error, or a tab opened before a
 * release asking for a chunk that is gone) inside the popover instead of
 * taking down the chat around it.
 */
class PanelLoadBoundary extends Component<
  { fallback: (retry: () => void) => ReactNode; onRetry: () => void; children: ReactNode },
  { failed: boolean }
> {
  override state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  override componentDidCatch(error: Error) {
    emitErrorLog(error.message, { 'error.type': 'emoji.panel_load' })
  }

  retry = () => {
    this.props.onRetry()
    this.setState({ failed: false })
  }

  override render() {
    return this.state.failed ? this.props.fallback(this.retry) : this.props.children
  }
}

interface Props {
  /** Receives the emoji to insert, already in the sender's skin tone. */
  onSelect: (emoji: string) => void
  /** Test id of the trigger; the panel and its parts derive theirs from it. */
  testId: string
  disabled?: boolean
}

/**
 * Emoji button for a message input. Opens the picker in a popover above
 * the input (recently used, categories, search in the app language, skin
 * tone) and hands the chosen emoji to `onSelect`, closing the picker. The
 * caller inserts it, for example with `useInsertAtCaret`, which also moves
 * focus back to the input.
 */
export function EmojiPickerButton({ onSelect, testId: tid, disabled }: Props) {
  const { t } = useTranslation()
  const pop = usePopover()
  const tone = useSettingsStore(s => s.settings.emoji_skin_tone)
  const changeSetting = usePlayerSettingChange()
  const [recents, setRecents] = useState<EmojiWithSkins[]>(() => loadRecents())
  const [EmojiPickerPanel, setPanel] = useState(lazyPanel)

  function choose(entry: EmojiWithSkins) {
    // Read storage again: another picker (room chat and DMs can both be
    // mounted) may have added entries since this one loaded.
    const next = addRecent(loadRecents(), entry)
    setRecents(next)
    saveRecents(next)
    pop.close()
    onSelect(applySkinTone(entry, tone))
  }

  return (
    <>
      <button
        type='button'
        className={styles.trigger}
        {...pop.triggerProps}
        aria-label={t('emoji.open')}
        title={t('emoji.open')}
        onPointerEnter={prefetchPanel}
        onFocus={prefetchPanel}
        disabled={disabled}
        {...testId(tid)}
      >
        <Icon name='smile' />
      </button>
      <Popover
        {...pop.popoverProps}
        placement='top-end'
        aria-label={t('emoji.picker')}
        className={styles.panel}
        testId={`${tid}-panel`}
      >
        <PanelLoadBoundary
          onRetry={() => setPanel(lazyPanel)}
          fallback={retry => (
            <div className={styles.status} role='alert' {...testId(`${tid}-load-failed`)}>
              {t('emoji.loadFailed')}{' '}
              <button type='button' className='btn btn-ghost btn-sm' onClick={retry}>
                {t('common.tryAgain')}
              </button>
            </div>
          )}
        >
          <Suspense
            fallback={
              <span className={styles.status} {...testId(`${tid}-loading`)}>
                {t('emoji.loading')}
              </span>
            }
          >
            <EmojiPickerPanel
              tid={tid}
              popId={pop.id}
              tone={tone}
              recents={recents}
              onChoose={choose}
              onToneChange={next => changeSetting('emoji_skin_tone', next)}
            />
          </Suspense>
        </PanelLoadBoundary>
      </Popover>
    </>
  )
}
