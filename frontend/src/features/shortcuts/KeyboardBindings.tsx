import {
  type AppHotkey,
  type Hotkey,
  type RecordedKeyPresses,
  useCustomHotkeys,
  useHotkeyRecorder,
} from '@tanstack/react-hotkeys'
import type { TFunction } from 'i18next'
import { type ReactNode, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  actionLabel,
  findBindingConflicts,
  GLOBAL_SCOPE,
  HAND_SCOPE,
  HotkeyKeys,
  STAGE_SCOPE,
  useHotkeyPlatform,
} from '@/ui/shortcuts'
import { testId } from '@/utils/testId'
import { ACTION_GROUPS, GAME_SCOPE_USES } from './catalog'
import styles from './KeyboardBindings.module.css'
import { useEffectiveAppHotkeys } from './useEffectiveAppHotkeys'

/** How Settings draws a titled group of rows. */
export type GroupRenderer = (props: { title: string; children: ReactNode }) => ReactNode

/** Title of a scope's group: a section name, or the game's lobby name. */
export function scopeTitle(scope: string | undefined, t: TFunction): string {
  switch (scope ?? GLOBAL_SCOPE) {
    case GLOBAL_SCOPE:
      return t('shortcuts.general.title')
    case HAND_SCOPE:
      return t('shortcuts.hand.title')
    case STAGE_SCOPE:
      return t('shortcuts.stage.title')
    default:
      return t(`lobby.gameNames.${scope}`, { defaultValue: scope })
  }
}

/**
 * The rebinding list of the keyboard settings: every action of the catalog
 * by group, each with its current keys, a button that records the next key
 * combination and a reset when it differs from the default. A combination
 * another action in an overlapping scope already uses is refused with the
 * name of that action, and recording goes on until a free one is pressed.
 * Changes go through TanStack's custom hotkeys, which `HotkeysRoot` saves
 * in the player settings.
 */
export function KeyboardBindings({ Group }: { Group: GroupRenderer }) {
  const { t } = useTranslation()
  const appHotkeys = useEffectiveAppHotkeys()
  const { customHotkeys, resetCustomHotkeys } = useCustomHotkeys()
  const customCount = Object.keys(customHotkeys).length

  return (
    <>
      {ACTION_GROUPS.map(group => (
        <Group key={group.scope} title={scopeTitle(group.scope, t)}>
          {group.ids.map(id => {
            const appHotkey = appHotkeys[id]
            if (!appHotkey) return null
            return <BindingRow key={id} appHotkey={appHotkey} isCustom={id in customHotkeys} />
          })}
        </Group>
      ))}
      <div className={styles.resetAll}>
        <button
          type='button'
          className='btn btn-ghost btn-sm'
          onClick={resetCustomHotkeys}
          disabled={customCount === 0}
          {...testId('hotkey-reset-all')}
        >
          {t('settings.keyboard.resetAll')}
        </button>
      </div>
    </>
  )
}

function BindingRow({ appHotkey, isCustom }: { appHotkey: AppHotkey; isCustom: boolean }) {
  const { t } = useTranslation()
  const { id } = appHotkey
  const label = actionLabel(appHotkey, t)
  const statusId = useId()
  const appHotkeys = useEffectiveAppHotkeys()
  const platform = useHotkeyPlatform()
  const { findConflicts, setCustomHotkey, resetCustomHotkey } = useCustomHotkeys()
  const [error, setError] = useState<string | null>(null)

  // TanStack's check (same scope or global, and keys that one press fires
  // even when written differently) plus ours for the shared hand and stage
  // scopes.
  const conflictsOf = (hotkey: Hotkey, pressed?: RecordedKeyPresses): AppHotkey[] => {
    const found = [
      ...findConflicts(id, hotkey, pressed),
      ...findBindingConflicts(id, hotkey, appHotkeys, GAME_SCOPE_USES, platform, pressed?.event),
    ]
    return found.filter((a, i) => found.findIndex(b => b.id === a.id) === i)
  }

  const conflictMessage = (other: AppHotkey) =>
    t('settings.keyboard.conflict', {
      action: actionLabel(other, t),
      group: scopeTitle(other.scope, t),
    })

  // TanStack resets without a check: the default may be taken by now.
  const reset = () => {
    const [other] = appHotkey.defaultHotkey
      ? findBindingConflicts(id, appHotkey.defaultHotkey, appHotkeys, GAME_SCOPE_USES, platform)
      : []
    if (other) {
      setError(t('settings.keyboard.resetConflict', { action: actionLabel(other, t) }))
      return
    }
    setError(null)
    resetCustomHotkey(id)
  }

  const recorder = useHotkeyRecorder({
    validate: (hotkey, pressed) => {
      const [other] = conflictsOf(hotkey, pressed)
      return other ? conflictMessage(other) : true
    },
    onRecord: (hotkey, pressed) => {
      setError(null)
      setCustomHotkey(id, hotkey, pressed)
    },
    // Backspace or Delete while recording leaves the action without a key.
    onClear: () => {
      setError(null)
      setCustomHotkey(id, null)
    },
    onCancel: () => setError(null),
    onReject: rejection => setError(rejection.message ?? t('settings.keyboard.invalid')),
  })

  const recording = recorder.isRecording

  return (
    <div
      className={styles.row}
      data-recording={recording || undefined}
      {...testId(`hotkey-row-${id}`)}
    >
      <div className={styles.label}>
        <span>{label}</span>
        <span id={statusId} className={styles.status} aria-live='polite'>
          {recording && !error && t('settings.keyboard.recording')}
        </span>
        {error && (
          <span className={styles.error} role='alert' {...testId(`hotkey-error-${id}`)}>
            {error}
          </span>
        )}
      </div>
      <div className={styles.controls}>
        <span className={styles.keys} {...testId(`hotkey-keys-${id}`)}>
          {recording ? (
            <span className={styles.waiting}>{t('settings.keyboard.pressKeys')}</span>
          ) : (
            <HotkeyKeys binding={appHotkey.hotkey} />
          )}
        </span>
        {recording ? (
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            onClick={recorder.cancelRecording}
            {...testId(`hotkey-cancel-${id}`)}
          >
            {t('common.cancel')}
          </button>
        ) : (
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            onClick={() => {
              setError(null)
              recorder.startRecording()
            }}
            aria-label={t('settings.keyboard.change', { action: label })}
            aria-describedby={statusId}
            {...testId(`hotkey-change-${id}`)}
          >
            {t('settings.keyboard.changeShort')}
          </button>
        )}
        {isCustom && !recording && (
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            onClick={reset}
            aria-label={t('settings.keyboard.reset', { action: label })}
            {...testId(`hotkey-reset-${id}`)}
          >
            {t('settings.keyboard.resetShort')}
          </button>
        )}
      </div>
    </div>
  )
}
